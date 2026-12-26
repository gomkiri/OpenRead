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
