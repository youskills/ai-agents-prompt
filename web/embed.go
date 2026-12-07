package web

import "embed"

// Assets 嵌入最小浏览/详情/复制页面静态资源，支持单二进制无外部构建依赖启动。
//
//go:embed index.html styles.css app.js
var Assets embed.FS
