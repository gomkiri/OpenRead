# OpenRead

OpenRead 是一个可自托管的 EPUB 阅读器，提供离线英汉查词、词汇等级划线和阅读进度同步。

## 启动发行包

解压发行包，进入解压后的目录并运行 `./openread`。Windows 下运行 `openread.exe`。打开 http://localhost:8080 并完成首次管理员设置。

发行包中的 `dictionary/ecdict.db` 提供本地查词和新导入 EPUB 的词汇标注，无需联网。整句翻译使用火山引擎，AI 精讲使用 DeepSeek。两项服务的密钥可在管理员的「设置」页填写。

## 从源码运行

在仓库根目录用 Go 1.27.1 和 Node.js 24.15+ 执行以下命令。

```sh
npm --prefix web ci
npm --prefix web run build
go run ./cmd/openread
```

源码运行时可将发行包里的 `dictionary/ecdict.db` 放到同名路径。已有的 `OPENREAD_ECDICT_PATH` 仍可用来指定原始 ECDICT SQLite 文件。

## 构建发行包

在仓库根目录运行 `bash scripts/package-release.sh`。脚本下载并校验固定版本的 ECDICT SQLite 资源，生成查词索引，再将后端程序、前端和词典打包到 `dist/`。已有上游压缩包时，可用 `ECDICT_ARCHIVE=/path/to/ecdict-sqlite-28.zip` 指定该文件。

词典来自 [ECDICT 1.0.28](https://github.com/skywind3000/ECDICT/releases/tag/1.0.28)。发行包包含上游的 [MIT 许可证和版权声明](licenses/ECDICT.txt)。

## 安卓独立版原型

原型面向 `arm64-v8a` 手机。需要 Go 1.27.1、Node.js 24.15+、Python 3.10+、JDK 17、Gradle 8.13、Android SDK 平台 35、Build Tools 35.0.0 和 NDK 28.2.13676358。Go Mobile 的版本锁定在 `android/bind/go.mod`。系统 WebView 需支持 AndroidX WebKit 的文档起始脚本。

准备好预处理词典 `dictionary/ecdict.db` 后，设置 `ANDROID_HOME` 并执行以下命令。可以用 `ECDICT_DB` 指定另一份预处理词典，用 `OPENREAD_GRADLE` 指定 Gradle 可执行文件。

```sh
npm --prefix web ci
bash scripts/package-android.sh
adb install -r dist/openread-android-arm64.apk
```

原型使用 Gradle 调试签名。升级安装需继续使用同一签名。首次安装会校验并展开内置词典，请为展开后的约 511 MiB 词典另留空间。账号、书库和进度按独立安卓应用的本机模式运行。在线翻译和 AI 精讲可在设置中分别配置。

真机验收先在飞行模式下首次打开 App，从系统文件选择器导入带图 EPUB，验证章节图片、词汇划线和离线查词。保存位置后强制结束应用，再打开该书确认续读。随后联网配置火山引擎，先查询一个未收录且未命中缓存的词，再点击「在线翻译」。调试包用 `adb logcat` 中的 `openread-acceptance` 消息记录鉴权、翻译 API 和上游请求次数，不记录待处理文本或密钥。
