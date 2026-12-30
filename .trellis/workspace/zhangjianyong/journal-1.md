# Journal - zhangjianyong (Part 1)

> AI development session journal
> Started: 2026-08-16

---



## Session 1: 实现 Go 本地文件浏览器

**Date**: 2026-08-16
**Task**: 实现 Go 本地文件浏览器

### Summary

完成受密码保护的本地文件浏览器，覆盖安全浏览、上传、下载和预览。

### Main Changes

- 新增 Go 服务、嵌入式 Web 界面和自动化测试。
- 使用 os.Root 防止符号链接和路径替换导致的根目录越界。

### Git Commits

(No commits - planning session)

### Testing

- [OK] go test -race ./...、go vet ./...、go build ./... 通过；本机 HTTP 登录与目录接口验收通过。

### Status

[OK] **Completed**

### Next Steps

- 在 Nginx HTTPS 反向代理下以 -cookie-secure 启动生产实例。


## Session 2: 修复 Markdown 纯文本预览

**Date**: 2026-08-16
**Task**: 修复 Markdown 纯文本预览

### Summary

明确支持 .md 与 .txt 在线预览，并保留二进制内容安全判定。

### Main Changes

- 增加 Markdown 详情/预览回归测试。

### Git Commits

(No commits - planning session)

### Testing

- [OK] go test -race ./...、go vet ./...、go build ./... 通过；真实 .md 文件 API 返回 preview=text。

### Status

[OK] **Completed**


## Session 3: 渲染 Markdown 文件

**Date**: 2026-08-16
**Task**: 渲染 Markdown 文件

### Summary

为 Markdown 预览增加服务端安全渲染和原文查看。

### Main Changes

- 使用 goldmark 将 .md 渲染为 HTML，前端显示渲染结果与可折叠原文。

### Git Commits

(No commits - planning session)

### Testing

- [OK] go test -race ./...、go vet ./...、go build ./... 通过；真实 Markdown 预览接口返回 html。

### Status

[OK] **Completed**


## Session 4: 完成文件浏览器 UI 交互优化

**Date**: 2026-08-16
**Task**: 完成文件浏览器 UI 交互优化

### Summary

完成浅色工具化 UI、桌面双栏与移动端详情、上传反馈、可访问性和响应式样式优化；未修改 Go API。

### Main Changes

- 重构 web/index.html、web/login.html、web/app.js、web/style.css
- 新增桌面列表/详情双栏和移动端返回路径
- 补充加载、错误、上传状态和 Markdown/媒体预览层级

### Git Commits

(No commits - planning session)

### Testing

- [OK] node --check web/app.js
- [OK] go test -race ./...
- [OK] go vet ./...
- [OK] go build ./...

### Status

[OK] **Completed**

### Next Steps

- 当前服务地址：http://127.0.0.1:8080


## Session 5: 修复详情预览横向溢出

**Date**: 2026-08-16
**Task**: 修复详情预览横向溢出

### Summary

新增 overflow-fix.css，约束详情元信息、Markdown、代码块、表格与媒体预览宽度，避免页面级横向溢出。

### Main Changes

- index.html 与 login.html 引入溢出修复样式
- 长文本换行，表格/代码块局部滚动，媒体限制最大宽度

### Git Commits

(No commits - planning session)

### Testing

- [OK] node --check web/app.js
- [OK] go test -race ./...
- [OK] go vet ./...
- [OK] go build ./...

### Status

[OK] **Completed**

### Next Steps

- 服务地址：http://127.0.0.1:8080


## Session 6: 增加 Markdown 独立预览窗口

**Date**: 2026-08-16
**Task**: 增加 Markdown 独立预览窗口

### Summary

启用 Goldmark GFM 表格等安全扩展，Markdown 文件点击后在新窗口独立渲染，新增元信息、下载和关闭操作。

### Main Changes

- 新增 web/markdown.html 独立阅读页
- 主列表 Markdown 点击打开新窗口，其他文件行为不变
- 增加表格渲染与静态阅读页回归测试

### Git Commits

(No commits - planning session)

### Testing

- [OK] node --check web/app.js
- [OK] go test -race ./...
- [OK] go vet ./...
- [OK] go build ./...

### Status

[OK] **Completed**

### Next Steps

- 服务地址：http://127.0.0.1:8080


## Session 7: 增加配置文件与系统服务脚本

**Date**: 2026-08-16
**Task**: 增加配置文件与系统服务脚本

### Summary

实现 JSON 配置加载与参数优先级，新增示例配置、启停脚本、用户级 systemd 模板和部署文档；通过 race 测试、vet、build 与脚本语法检查。

### Git Commits

(No commits - planning session)

### Status

[OK] **Completed**


## Session 8: 公开发布本地文件浏览器

**Date**: 2026-08-20
**Task**: 公开发布本地文件浏览器
**Branch**: `main`

### Summary

初始化 Git 仓库，排除真实配置与本机运行产物，创建并推送公开 GitHub 仓库。

### Git Commits

| Hash | Message |
|------|---------|
| `649b9b6` | (see git log) |

### Status

[OK] **Completed**


## Session 9: 完成 Trellis 项目规范初始化
<!-- trellis-session: v=2 fp=3d3be94230d643bf -->

**Date**: 2026-09-21
**Task**: 完成 Trellis 项目规范初始化
**Branch**: `main`

### Summary

基于 Go 后端与原生 JavaScript 前端补齐后端、前端开发规范和真实代码示例，完成校验并归档 00-bootstrap-guidelines 任务。

### Git Commits

(No commits - planning session)

### Status

[OK] **Completed**


## Session 10: 清理 Git 忽略项
<!-- trellis-session: v=2 fp=4cf463a14a23d38e -->

**Date**: 2026-09-21
**Task**: 清理 Git 忽略项
**Branch**: `main`

### Summary

移除 .gitignore 中对 Trellis、Codex、Agent 配置和 AGENTS.md 的宽泛忽略，仅保留本地配置、日志、PID 与构建二进制；完成测试、vet 和构建验证。

### Git Commits

| Hash | Message |
|------|---------|
| `4600d08` | chore: 清理非必要的 Git 忽略项 |

### Status

[OK] **Completed**


## Session 11: 目录路由优化与本地部署
<!-- trellis-session: v=2 fp=db8646720e0441bf -->

**Date**: 2026-09-30
**Task**: 目录路由优化与本地部署
**Branch**: `feat/web-directory-routing`

### Summary

实现目录URL恢复、浏览历史、登录返回与错误恢复，补充竞态保护；测试与浏览器验收通过。已更新用户级local-file-browser服务并验证8080登录、目录及新版脚本；旧程序备份位于/home/zhangjianyong/.local/state/local-file-browser-deploy.efwXQi/local-file-browser.previous。

### Main Changes

- 更新目录路由及登录返回，任务已归档，本地systemd服务部署完成

### Git Commits

| Hash | Message |
|------|---------|
| `c297e00` | fix(web): 刷新保留目录并同步浏览历史 |

### Testing

- [OK] Go竞态测试、静态检查、构建、9项Node回归及真实浏览器验收通过；部署后认证与目录请求返回200

### Status

[OK] **Completed**

### Next Steps

- 无待办；未推送远程


## Session 12: HTML 网页预览实现与本地部署
<!-- trellis-session: v=2 fp=ed41dcea35b008a5 -->

**Date**: 2026-10-16
**Task**: HTML 网页预览实现与本地部署
**Branch**: `feat/html-page-preview`

### Summary

支持 HTML/HTM 新窗口渲染和相对资源，完成权限隔离、自动测试和浏览器验收；已编译更新本地用户服务并验证，保留原二进制备份。

### Git Commits

| Hash | Message |
|------|---------|
| `1ca91b6` | feat(web): 支持 HTML 文件新窗口网页预览 |

### Testing

- [OK] Go race/vet/build、前端 10 项测试、真实浏览器与部署接口验证通过

### Status

[OK] **Completed**


## Session 13: 文件列表排序及本机部署
<!-- trellis-session: v=2 fp=77efd1c42e6829d6 -->

**Date**: 2026-10-26
**Task**: 文件列表排序及本机部署
**Branch**: `feat/file-list-sorting`

### Summary

实现默认修改时间降序及六种排序模式，目录优先；通过独立审查后提交并部署本机用户级服务。

### Main Changes

- 本机 127.0.0.1:8080 已运行新版本，旧程序备份保留于 ~/.local/state/local-file-browser/backups/local-file-browser-before-sorting-908431d。临时 18080 预览已停止。

### Git Commits

| Hash | Message |
|------|---------|
| `908431d` | feat(web): 增加文件排序并默认最新修改优先 |

### Testing

- [OK] 15 项 Node 回归、Go 竞态测试、go vet、构建通过；Chrome 六种排序和 1440/375/320 像素布局验证通过；部署后登录、列表及静态资源验证通过。

### Status

[OK] **Completed**


## Session 14: 跨目录文件搜索及本地部署
<!-- trellis-session: v=2 fp=8f8df26a3ed1bef0 -->

**Date**: 2026-10-29
**Task**: 跨目录文件搜索及本地部署
**Branch**: `feat/deep-file-discovery`

### Summary

实现文件名及路径后缀搜索，完成质量验证并部署到本地正式服务。

### Main Changes

- 支持全库/当前目录搜索、完整路径结果、预览及打开所在目录；采用有预算的广度优先扫描与安全路径探测。
- 旧程序已备份至 ~/.local/state/local-file-browser/backups/pre-search-e55f95f-KghPgS/local-file-browser；替换构建程序后重启 local-file-browser.service，关闭8081临时预览。

### Git Commits

| Hash | Message |
|------|---------|
| `e55f95f` | feat(search): 支持跨目录文件名及路径搜索 |

### Testing

- [OK] Go race/vet/build、21项Node测试、桌面及手机浏览器检查通过。
- [OK] 8080正式服务登录、首页搜索控件、列表、示例路径搜索和预览均返回200，服务active/running。

### Status

[OK] **Completed**

### Next Steps

- 大型文件库出现部分结果提示时，可切换当前项目目录缩小范围。


## Session 15: 完成 Markdown 阅读优化并合并主分支
<!-- trellis-session: v=2 fp=3ab1d61edf3705f0 -->

**Date**: 2026-11-06
**Task**: 完成 Markdown 阅读优化并合并主分支
**Branch**: `main`

### Summary

完成桌面与手机 Markdown 阅读优化，提交并合并本地主分支；任务已归档。

### Main Changes

- 整页阅读、响应式目录、代码高亮与复制、主题字号记忆、相对图片及文档链接导航。

### Git Commits

| Hash | Message |
|------|---------|
| `884c05b` | feat(markdown): 优化桌面与手机阅读体验 |
| `e3c5d04` | merge: 合并 Markdown 阅读优化到主分支 |

### Testing

- [OK] 30 项 Node 行为测试、Go race/vet/build、桌面与手机真实浏览器验收通过。

### Status

[OK] **Completed**

### Next Steps

- 尚未推送远程或部署运行服务。


## Session 16: 目录快捷路径收藏及本地部署
<!-- trellis-session: v=2 fp=097a9abbf3ef3cbf -->

**Date**: 2026-11-07
**Task**: 目录快捷路径收藏及本地部署
**Branch**: `feat/directory-shortcuts`

### Summary

完成共享目录收藏、快捷跳转、改名与排序；桌面侧栏和手机弹窗适配；备份旧程序并更新用户级本地服务，正式8080端口验证通过。

### Main Changes

- 新增版本化JSON原子存储、认证API和多设备并发冲突处理
- 提交后替换本地程序并重启local-file-browser用户服务，保留配置与密码，旧程序备份位于/tmp/local-file-browser-deploy.i0WO7v/previous-binary

### Git Commits

| Hash | Message |
|------|---------|
| `efd9229` | feat(shortcuts): 增加共享目录快捷路径收藏 |

### Testing

- [OK] 37项Node测试及Go race/vet/build通过，桌面和手机交互、跨设备、重启恢复通过
- [OK] 正式8080服务登录、目录读取、收藏读写、桌面和手机界面验证通过，验证收藏已移除

### Status

[OK] **Completed**


## Session 17: Markdown 双链修复及本地部署
<!-- trellis-session: v=2 fp=0304f4c145475c9a -->

**Date**: 2026-11-07
**Task**: Markdown 双链修复及本地部署
**Branch**: `feat/directory-shortcuts`

### Summary

实现 Obsidian 双链、库根路径解析和标题跳转；自动化及实际服务浏览器验收通过，已备份并部署本地用户服务。

### Main Changes

- 支持双链别名、中文路径、省略扩展名、同页与跨文档标题，保留普通 Markdown 和安全边界

### Git Commits

| Hash | Message |
|------|---------|
| `79f171a` | fix(markdown): 支持 Obsidian 索引双链跳转 |

### Testing

- [OK] go test -race、go vet、Go 构建、37 项 Node 测试、独立复核及实际服务 6 个链接/桌面手机/返回历史通过

### Status

[OK] **Completed**


## Session 18: Markdown 图片预览修复及本地部署
<!-- trellis-session: v=2 fp=cf34ffefe69119f7 -->

**Date**: 2026-11-07
**Task**: Markdown 图片预览修复及本地部署
**Branch**: `feat/directory-shortcuts`

### Summary

修复 Obsidian 图片链接、图片嵌入及阅读目录固定，完成共享大图预览并部署至本地 8080 服务。

### Main Changes

- 支持图片双链、嵌入、大图缩放与手机触摸，关闭恢复焦点与阅读位置
- 恢复阅读页目录 sticky，修复旧导航请求竞态并隔离 SVG 原图脚本

### Git Commits

| Hash | Message |
|------|---------|
| `86c5a33` | fix(markdown): 修复图片预览与目录固定滚动 |

### Testing

- [OK] Go race/vet/build、Node 39 项及独立检查通过
- [OK] 部署后真实文档桌面及手机、触摸缩放、详情预览和六个笔记链接回归通过

### Status

[OK] **Completed**


## Session 19: Markdown 阅读页在新标签页打开链接
<!-- trellis-session: v=2 fp=c8988ad0323036ab -->

**Date**: 2026-11-30
**Task**: Markdown 阅读页在新标签页打开链接
**Branch**: `main`

### Summary

确认独立阅读页的外链和跨文档、文件、目录链接使用新标签页，文内锚点和图片弹层在原页操作。
Topics: [.trellis/spec/frontend/markdown-reader.md](../../spec/frontend/markdown-reader.md)

### Git Commits

(No commits - planning session)

### Testing

- [OK] Go 竞态测试、39 项 Node 测试及 Chrome 桌面和手机尺寸点击验证通过

### Status

[OK] **Completed**


## Session 20: 复制和打开库内磁盘路径
<!-- trellis-session: v=2 fp=c3672d02f215fd4e -->

**Date**: 2026-12-02
**Task**: 复制和打开库内磁盘路径
**Branch**: `main`

### Summary

文件列表和搜索结果支持复制服务端绝对路径；在搜索框提交完整路径可进入目录或打开文件，库内符号链接保留浏览时的名称。
Topics: [.trellis/spec/backend/file-browser-contract.md](../../spec/backend/file-browser-contract.md)

### Git Commits

(No commits - planning session)

### Status

[OK] **Completed**


## Session 21: 文件新标签页与当前目录路径复制
<!-- trellis-session: v=2 fp=fbbf5083f6db93cc -->

**Date**: 2026-12-02
**Task**: 文件新标签页与当前目录路径复制
**Branch**: `main`

### Summary

已确认文件与目录的标签页行为和当前目录复制入口，并在本地服务验证。
Topics: [.trellis/spec/backend/file-browser-contract.md](../../spec/backend/file-browser-contract.md)

### Git Commits

(No commits - planning session)

### Status

[OK] **Completed**


## Session 22: 文件右键菜单直接浏览图片、PDF 和 Markdown
<!-- trellis-session: v=2 fp=8bdf8a40f6835351 -->

**Date**: 2026-12-03
**Task**: 文件右键菜单直接浏览图片、PDF 和 Markdown
**Branch**: `main`

### Summary

修正并部署文件打开路由，记录新标签页的浏览行为。
Topics: [.trellis/spec/frontend/markdown-reader.md](../../spec/frontend/markdown-reader.md)

### Git Commits

(No commits - planning session)

### Status

[OK] **Completed**


## Session 23: 将系统 /tmp 加入可访问目录
<!-- trellis-session: v=2 fp=9e4feee30c07db10 -->

**Date**: 2026-12-30
**Task**: 将系统 /tmp 加入可访问目录
**Branch**: `main`

### Summary

在文件浏览器根目录增加独立的 /tmp 挂载入口，路径解析、文件操作和边界校验继续使用各自的 os.Root。
Topics: [.trellis/spec/backend/file-browser-contract.md](../../spec/backend/file-browser-contract.md)

### Main Changes

- 根目录列表显示 /tmp，内部使用 @tmp 虚拟路径，绝对路径输入可解析到 /tmp。
- 文件列表、预览、下载、上传、搜索范围和快捷收藏支持 /tmp 挂载。

### Git Commits

(No commits - planning session)

### Testing

- [OK] go test ./...、go test -race ./...、go vet ./...、go build ./... 和 Node 测试通过。

### Status

[OK] **Completed**
