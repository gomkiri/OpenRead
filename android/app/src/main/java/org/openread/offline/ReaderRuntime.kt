package org.openread.offline

import android.content.Context
import android.content.pm.ApplicationInfo
import android.os.StatFs
import android.util.Log
import org.openread.bridge.mobile.Mobile
import org.openread.bridge.mobile.Server
import java.io.File
import java.io.IOException
import java.security.DigestInputStream
import java.security.MessageDigest

internal data class RunningReader(val server: Server, val dictionaryWarning: String?)

internal object ReaderRuntime {
    private var running: RunningReader? = null

    @Synchronized
    fun start(context: Context): RunningReader {
        running?.let { return it }

        val data = File(context.filesDir, "reader").ensureDirectory()
        val staging = File(data, "staging").ensureDirectory()
        val web = prepareWeb(context, data)
        val (dictionary, warning) = prepareDictionary(context, data)
        val debug = context.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0
        val server = Mobile.start(data.path, staging.path, web.path, dictionary.path, ReaderSecrets(data), debug)
        if (warning == null) {
            dictionary.parentFile?.listFiles()?.filter { it != dictionary && it.extension == "db" }
                ?.forEach { it.delete() }
        }
        return RunningReader(server, warning).also { running = it }
    }

    private fun prepareWeb(context: Context, data: File): File {
        val installedAt = context.packageManager.getPackageInfo(context.packageName, 0).lastUpdateTime
        val target = File(data, "web-$installedAt")
        if (File(target, "index.html").isFile) return target
        val staged = File(data, "web.tmp")
        staged.deleteRecursively()
        try {
            copyAssets(context, "web", staged)
            if (!File(staged, "index.html").isFile || !staged.renameTo(target)) {
                throw IOException("无法安装阅读页面。")
            }
        } finally {
            staged.deleteRecursively()
        }
        data.listFiles()?.filter { it != target && it.name.matches(Regex("web-\\d+")) }
            ?.forEach { it.deleteRecursively() }
        return target
    }

    private fun copyAssets(context: Context, asset: String, target: File) {
        val children = context.assets.list(asset).orEmpty()
        if (children.isEmpty()) {
            context.assets.open(asset).use { input -> target.outputStream().use { input.copyTo(it) } }
        } else {
            target.ensureDirectory()
            for (name in children) copyAssets(context, "$asset/$name", File(target, name))
        }
    }

    private fun prepareDictionary(context: Context, data: File): Pair<File, String?> {
        val folder = File(data, "dictionary").ensureDirectory()
        val metadata = context.assets.open("dictionary.version").bufferedReader().use { it.readLines() }
        val sha = metadata[0]
        val size = metadata[1].toLong()
        check(sha.matches(Regex("[0-9a-f]{64}")) && size > 0)
        val target = File(folder, "$sha.db")
        if (target.isFile && target.length() == size) return target to null

        val staged = File(folder, "install.tmp")
        staged.delete()
        try {
            val available = StatFs(folder.path).availableBytes
            if (available < size) {
                val missing = (size - available + (1 shl 20) - 1) / (1 shl 20)
                throw IOException("还需释放约 $missing MiB 空间才能安装词典。")
            }
            val started = android.os.SystemClock.elapsedRealtime()
            val digest = MessageDigest.getInstance("SHA-256")
            DigestInputStream(context.assets.open("ecdict.db"), digest).use { input ->
                staged.outputStream().use { output ->
                    input.copyTo(output, 256 * 1024)
                    output.fd.sync()
                }
            }
            val actual = digest.digest().joinToString("") { "%02x".format(it.toInt() and 0xff) }
            if (staged.length() != size || actual != sha) {
                throw IOException("词典校验或安装失败，请重试。")
            }
            Mobile.verifyDictionary(staged.path)
            if (!staged.renameTo(target)) throw IOException("无法安装词典，请重试。")
            Log.i("OpenRead", "Dictionary installed: $size bytes in ${android.os.SystemClock.elapsedRealtime() - started} ms")
            return target to null
        } catch (failure: Exception) {
            val previous = folder.listFiles().orEmpty().filter { it != target && it.extension == "db" }
                .sortedByDescending { it.lastModified() }
                .firstOrNull { runCatching { Mobile.verifyDictionary(it.path) }.isSuccess }
            if (previous != null) return previous to "词典更新待重试，正在使用已安装的版本。"
            throw failure
        } finally {
            staged.delete()
        }
    }

    private fun File.ensureDirectory(): File {
        if (!isDirectory && !mkdirs()) throw IOException("无法创建应用私有目录。")
        return this
    }
}
