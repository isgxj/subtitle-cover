# subtitle-cover

Windows 全宽置顶黑条，用来挡住全屏视频字幕。

- 默认高度约屏高 10%，底边距屏幕底部 8%
- 上下边缘拖动可改高度，内部拖动只能上下移动
- 宽度始终 100%
- `Esc`（鼠标在黑条上）或右键关闭

```powershell
go build -ldflags="-H windowsgui -s -w" -o subtitle-cover.exe
```
