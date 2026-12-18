package ui

import "rbeditor/internal/render"

// drawMenuIcon 绘制菜单栏 14×14 描边图标（opacity .78）。
func (c *canvas) drawMenuIcon(name string, x, y, size float32, col render.Color) {
	const op = 0.78
	switch name {
	case "file":
		c.svgStroke("M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z", x, y, size, col, 1.8, op)
		c.svgStroke("M14 3v6h6", x, y, size, col, 1.8, op)
	case "edit":
		c.svgStroke("M4 20h4L19 9l-4-4L4 16v4z", x, y, size, col, 1.8, op)
		c.svgStroke("M13.5 6.5l4 4", x, y, size, col, 1.8, op)
	case "github":
		c.svgStroke("M9 19c-4.3 1.4-4.3-2.5-6-3m12 5v-3.5c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.4 5.5-6a4.6 4.6 0 0 0-1.3-3.2 4.3 4.3 0 0 0-.1-3.2s-1.1-.3-3.5 1.3a12.3 12.3 0 0 0-6.2 0C6.5 2.8 5.4 3.1 5.4 3.1a4.3 4.3 0 0 0-.1 3.2A4.6 4.6 0 0 0 4 9.5c0 4.6 2.7 5.7 5.5 6-.6.6-.6 1.2-.5 2V21", x, y, size, col, 1.8, op)
	case "new":
		c.svgStroke("M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z", x, y, size, col, 1.8, op)
		c.svgStroke("M14 3v6h6", x, y, size, col, 1.8, op)
		c.svgStroke("M12 13v6M9 16h6", x, y, size, col, 1.8, op)
	case "import":
		c.svgStroke("M12 3v12", x, y, size, col, 1.8, op)
		c.svgStroke("M8 11l4 4 4-4", x, y, size, col, 1.8, op)
		c.svgStroke("M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2", x, y, size, col, 1.8, op)
	case "open":
		c.svgStroke("M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", x, y, size, col, 1.8, op)
	case "save":
		c.svgStroke("M5 3h11l3 3v13a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z", x, y, size, col, 1.8, op)
		c.svgStroke("M7 3v5h8V3", x, y, size, col, 1.8, op)
		c.svgStroke("M7 21v-7h10v7", x, y, size, col, 1.8, op)
	case "export":
		c.svgStroke("M12 15V3", x, y, size, col, 1.8, op)
		c.svgStroke("M8 7l4-4 4 4", x, y, size, col, 1.8, op)
		c.svgStroke("M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2", x, y, size, col, 1.8, op)
	case "copy":
		c.svgStroke("M11 9h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-7a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2z", x, y, size, col, 1.8, op)
		c.svgStroke("M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1", x, y, size, col, 1.8, op)
	case "paste":
		c.svgStroke("M10 2h4a1 1 0 0 1 1 1v2a1 1 0 0 1-1 1h-4a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1z", x, y, size, col, 1.8, op)
		c.svgStroke("M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2", x, y, size, col, 1.8, op)
	case "undo":
		c.svgStroke("M9 14L4 9l5-5", x, y, size, col, 1.8, op)
		c.svgStroke("M4 9h10a6 6 0 0 1 6 6v1", x, y, size, col, 1.8, op)
	case "redo":
		c.svgStroke("M15 14l5-5-5-5", x, y, size, col, 1.8, op)
		c.svgStroke("M20 9H10a6 6 0 0 0-6 6v1", x, y, size, col, 1.8, op)
	case "song":
		c.svgStroke("M9 18V5l11-2v13", x, y, size, col, 1.8, op)
		c.svgCircleStroke(6, 18, 3, x, y, size, col, 1.8, op)
		c.svgCircleStroke(17, 16, 3, x, y, size, col, 1.8, op)
	case "cover":
		c.svgStroke("M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z", x, y, size, col, 1.8, op)
		c.svgCircleStroke(8.5, 8.5, 1.5, x, y, size, col, 1.8, op)
		c.svgStroke("M21 15l-5-5L5 21", x, y, size, col, 1.8, op)
	}
}

// drawToolIcon 绘制放置工具 15×15 图标（统一 24 网格，strokeWidth 1.9）。
func (c *canvas) drawToolIcon(tool Tool, x, y, size float32, col render.Color, opacity float32) {
	switch tool {
	case ToolSelect:
		c.svgStroke("M5 3l6 17 2.4-6.6L20 11z", x, y, size, col, 1.9, opacity)
	case ToolNote:
		c.svgCircleStroke(12, 12, 7.5, x, y, size, col, 1.9, opacity)
		c.svgCircleFill(12, 12, 2.3, x, y, size, col, opacity)
	case ToolSlide:
		c.svgStroke("M4 19L19 6", x, y, size, col, 1.9, opacity)
		c.svgStroke("M15 6h4v4", x, y, size, col, 1.9, opacity)
		c.svgCircleFill(4, 19, 1.7, x, y, size, col, opacity)
	case ToolBPM:
		c.svgStroke("M9 3h6l4 18H5L9 3z", x, y, size, col, 1.9, opacity)
		c.svgStroke("M12 7l4 9", x, y, size, col, 1.9, opacity)
	case ToolReflect:
		c.svgCircleStroke(5, 12, 2.5, x, y, size, col, 1.9, opacity)
		c.svgStroke("M8 12h8", x, y, size, col, 1.9, opacity)
		c.svgStroke("M13.5 9l3 3-3 3", x, y, size, col, 1.9, opacity)
	case ToolChain:
		c.svgStroke("M9 17H7A5 5 0 0 1 7 7h2", x, y, size, col, 1.9, opacity)
		c.svgStroke("M15 7h2a5 5 0 1 1 0 10h-2", x, y, size, col, 1.9, opacity)
		c.svgStroke("M8 12h8", x, y, size, col, 1.9, opacity)
	case ToolSpeed:
		c.svgStroke("M4 16a8 8 0 1 1 16 0", x, y, size, col, 1.9, opacity)
		c.svgStroke("M12 16l4.5-5.5", x, y, size, col, 1.9, opacity)
		c.svgCircleFill(12, 16, 1.5, x, y, size, col, opacity)
	}
}

// drawSpeakerIcon 绘制侧轨标题里的喇叭图标（11×11，viewBox 24，strokeWidth 2）。
func (c *canvas) drawSpeakerIcon(x, y float32, muted bool, col render.Color) {
	const size = 11
	c.svgFill("M4 9v6h4l5 4V5L8 9H4z", x, y, size, col, 1)
	if muted {
		c.svgStroke("M16.5 9.5l5 5M21.5 9.5l-5 5", x, y, size, col, 2, 1)
	} else {
		c.svgStroke("M16.5 9a4.5 4.5 0 0 1 0 6", x, y, size, col, 2, 1)
		c.svgStroke("M19 6.5a8 8 0 0 1 0 11", x, y, size, col, 2, 1)
	}
}
