package ui

import (
	"syscall"
	"unsafe"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

type uiRect struct {
	L, T, R, B float32
}

func (r uiRect) w() float32 { return r.R - r.L }
func (r uiRect) h() float32 { return r.B - r.T }
func (r uiRect) contains(x, y float32) bool {
	return x >= r.L && x < r.R && y >= r.T && y < r.B
}

type menuItemDef struct {
	cmd   string
	label string
	hint  string
	icon  string
}

type menuDef struct {
	icon  string
	label string
	items []menuItemDef
}

var menuDefs = []menuDef{
	{icon: "file", label: "文件", items: []menuItemDef{
		{cmd: "new", label: "新建工程", hint: "Ctrl+N", icon: "new"},
		{cmd: "select", label: "选曲…", hint: "Ctrl+M", icon: "open"},
		{cmd: "import", label: "导入 .rb 谱面…", hint: "Ctrl+O", icon: "import"},
		{cmd: "open", label: "打开工程…", hint: "Ctrl+Shift+O", icon: "open"},
		{cmd: "save", label: "保存工程", hint: "Ctrl+S", icon: "save"},
		{cmd: "export", label: "导出 .rb 谱面…", hint: "Ctrl+E", icon: "export"},
	}},
	{icon: "edit", label: "编辑", items: []menuItemDef{
		{cmd: "copy", label: "复制", hint: "Ctrl+C", icon: "copy"},
		{cmd: "paste", label: "粘贴到播放头", hint: "Ctrl+V", icon: "paste"},
		{cmd: "undo", label: "撤销", hint: "Ctrl+Z", icon: "undo"},
		{cmd: "redo", label: "重做", hint: "Ctrl+Shift+Z", icon: "redo"},
		{cmd: "song", label: "歌曲信息…", icon: "song"},
		{cmd: "cover", label: "设置封面…", icon: "cover"},
	}},
}

var diffLabels = []string{"Basic", "Medium", "Hard", "Special"}

const (
	diffTabPadX float32 = 10 // 难度页签左右内边距
	diffTabGap  float32 = 6  // 难度名与 offset 数字之间的间距
)

type menuBtnGeom struct {
	icon  string
	label string
	rect  uiRect
}

type menuPanelGeom struct {
	rect  uiRect
	items []uiRect
}

type menuBarGeom struct {
	btnY, btnH, lineH float32
	buttons           []menuBtnGeom
	github            uiRect
	tabContainer      uiRect
	tabs              []uiRect
	tabLabels         []string
	skinContainer     uiRect
	skinBtns          [2]uiRect
	panels            []menuPanelGeom
}

// menuBarGeom 统一计算顶部菜单栏的绘制与命中几何，与菜单栏 CSS 数值对齐。
func (a *App) menuBarGeom(c *canvas) menuBarGeom {
	contentH := menuBarH - c.bw
	btnStyle := c.textStyle(12.5, 400, render.Hex(0xb8c5d9))
	lineH := c.lhText("文件", 12.5, 400)
	btnH := 12 + lineH
	btnY := (contentH - btnH) / 2

	g := menuBarGeom{btnY: btnY, btnH: btnH, lineH: lineH}
	x := float32(56)
	for _, d := range menuDefs {
		tw := c.measure(d.label, btnStyle)
		bw := 22 + 14 + 6 + tw
		g.buttons = append(g.buttons, menuBtnGeom{
			icon: d.icon, label: d.label,
			rect: uiRect{L: x, T: btnY, R: x + bw, B: btnY + btnH},
		})

		// 下拉面板：宽度 224，padding 6，1px 边框，菜单项高 14 + 行盒
		panelTop := btnY + btnH + 6
		panelW := float32(224)
		itemH := 14 + c.lhText("新建工程", 12.5, 400)
		panelH := 2*(6+c.bw) + float32(len(d.items))*itemH
		pr := uiRect{L: x, T: panelTop, R: x + panelW, B: panelTop + panelH}
		pg := menuPanelGeom{rect: pr}
		for i := range d.items {
			itTop := pr.T + 6 + c.bw + float32(i)*itemH
			pg.items = append(pg.items, uiRect{
				L: pr.L + 6 + c.bw, T: itTop,
				R: pr.R - 6 - c.bw, B: itTop + itemH,
			})
		}
		g.panels = append(g.panels, pg)
		x += bw + 2
	}
	// Github 按钮
	ghTW := c.measure("Github", btnStyle)
	ghW := 22 + 14 + 6 + ghTW
	g.github = uiRect{L: x, T: btnY, R: x + ghW, B: btnY + btnH}

	// 难度页签：每个页签 = 难度名 + 该难度的等级数值（如「Hard 10」，1..12），左右拖拽调等级。
	// 等级数值的宽度固定按两位数字（12）预留，拖拽时数字位数变化不会让页签左右抖动。
	tabStyle := c.textStyle(11.5, 400, render.Hex(0x8b9bb2))
	tabValStyle := c.monoStyle(10, 400, render.Hex(0x8b9bb2))
	tabLH := c.lhText("Basic", 11.5, 400)
	tabH := 10 + tabLH
	tabValW := c.measure("12", tabValStyle)
	tabW := make([]float32, len(diffLabels))
	total := float32(0)
	for i, d := range diffLabels {
		tabW[i] = diffTabPadX + c.measure(d, tabStyle) + diffTabGap + tabValW + diffTabPadX
		total += tabW[i]
		if i > 0 {
			total += 2
		}
	}
	contW := total + 6 + 2*c.bw
	contH := tabH + 6 + 2*c.bw
	contX := c.w - 12 - contW
	contY := (contentH - contH) / 2
	g.tabContainer = uiRect{L: contX, T: contY, R: contX + contW, B: contY + contH}
	g.tabLabels = diffLabels
	tx := contX + c.bw + 3
	ty := contY + c.bw + 3
	for i := range diffLabels {
		g.tabs = append(g.tabs, uiRect{L: tx, T: ty, R: tx + tabW[i], B: ty + tabH})
		tx += tabW[i] + 2
	}

	// v3.29：编辑器皮肤切换（经典 / 悠久），紧挨难度页签左侧，同高胶囊容器。
	const skinPadX float32 = 11
	skinLabels := [2]string{"经典", "悠久"}
	skinStyle := c.textStyle(11.5, 400, render.Hex(0x8b9bb2))
	skinW := [2]float32{}
	skinTotal := float32(0)
	for i, lb := range skinLabels {
		skinW[i] = skinPadX + c.measure(lb, skinStyle) + skinPadX
		skinTotal += skinW[i]
		if i > 0 {
			skinTotal += 2
		}
	}
	sContW := skinTotal + 6 + 2*c.bw
	sContX := contX - 12 - sContW
	if minX := g.github.R + 20; sContX < minX {
		sContX = minX
	}
	sContY := contY
	sContH := contH
	g.skinContainer = uiRect{L: sContX, T: sContY, R: sContX + sContW, B: sContY + sContH}
	sx := sContX + c.bw + 3
	sy := sContY + c.bw + 3
	for i := range skinLabels {
		g.skinBtns[i] = uiRect{L: sx, T: sy, R: sx + skinW[i], B: sy + tabH}
		sx += skinW[i] + 2
	}
	return g
}

func (g menuBarGeom) itemIndex(panelIdx int, x, y float32) int {
	if panelIdx < 0 || panelIdx >= len(g.panels) {
		return -1
	}
	for i, r := range g.panels[panelIdx].items {
		if r.contains(x, y) {
			return i
		}
	}
	return -1
}

// updateMenuHover 根据鼠标位置刷新菜单栏/面板的悬停态。
func (a *App) updateMenuHover(x, y float32) {
	g := a.menuBarGeom(newCanvas(a, a.r))
	a.menuHoverBtn = -1
	a.menuHoverItm = -1
	a.githubHover = false
	a.diffHover = -1
	a.editorSkinHoverBtn = 0

	if a.menuOpen >= 0 && a.menuOpen < len(g.panels) && g.panels[a.menuOpen].rect.contains(x, y) {
		a.menuHoverItm = g.itemIndex(a.menuOpen, x, y)
	}
	if y < menuBarH {
		for i, b := range g.buttons {
			if b.rect.contains(x, y) {
				a.menuHoverBtn = i
			}
		}
		if g.github.contains(x, y) {
			a.githubHover = true
		}
		for i, r := range g.skinBtns {
			if r.contains(x, y) {
				a.editorSkinHoverBtn = i + 1
			}
		}
		for i, r := range g.tabs {
			if r.contains(x, y) {
				a.diffHover = i
			}
		}
	}
}

// menuMouseDown 处理菜单栏、展开面板、难度页签及 Github 的鼠标按下。
// 返回 true 表示本次点击已被菜单栏消费。
func (a *App) menuMouseDown(x, y float32) bool {
	g := a.menuBarGeom(newCanvas(a, a.r))

	// 1) 展开的面板优先命中
	if a.menuOpen >= 0 && a.menuOpen < len(g.panels) {
		p := g.panels[a.menuOpen]
		if idx := g.itemIndex(a.menuOpen, x, y); idx >= 0 {
			cmd := menuDefs[a.menuOpen].items[idx].cmd
			a.menuOpen = -1
			a.menuHoverItm = -1
			a.execMenuCommand(cmd)
			return true
		}
		if p.rect.contains(x, y) {
			return true // 点击面板内边距：吞掉，不落到画布
		}
	}

	// 2) 顶部菜单栏
	if y < menuBarH {
		for i, b := range g.buttons {
			if b.rect.contains(x, y) {
				if a.menuOpen == i {
					a.menuOpen = -1
				} else {
					a.menuOpen = i
				}
				a.menuHoverItm = -1
				return true
			}
		}
		if g.github.contains(x, y) {
			a.menuOpen = -1
			a.menuHoverItm = -1
			a.openGithub()
			return true
		}
		for i, r := range g.skinBtns {
			if r.contains(x, y) {
				a.menuOpen = -1
				a.menuHoverItm = -1
				a.setEditorSkin(demoSkinOrder[i])
				return true
			}
		}
		for i, r := range g.tabs {
			if r.contains(x, y) {
				a.menuOpen = -1
				a.menuHoverItm = -1
				// 按下先记起点：松手时没拖动才切难度，拖动了则是左右调该难度的等级
				a.diffTabMouseDown(i, x)
				return true
			}
		}
		a.menuOpen = -1
		return true
	}

	// 3) 菜单展开时点击外部：只关闭菜单，不拦截本次点击（与上游 window mousedown 监听一致，
	//    关闭菜单的同时目标控件/画布仍能收到这次按下）。
	if a.menuOpen >= 0 {
		a.menuOpen = -1
		a.menuHoverItm = -1
	}
	return false
}

// setEditorSkin 切换编辑器画布皮肤（v3.29 顶栏经典/悠久）。演示模式打开时同步演示皮肤。
func (a *App) setEditorSkin(sk demoSkin) {
	if a.demo != nil && a.demo.active {
		a.setDemoSkin(sk)
		return
	}
	a.editorSkin = sk
}

// switchDifficulty 先保存当前难度谱面，再载入目标难度（与上游 App.tsx 一致）。
func (a *App) switchDifficulty(d chart.Difficulty) {
	if d == a.State.Difficulty {
		return
	}
	if a.diffStore == nil {
		a.diffStore = make(map[chart.Difficulty]chartSnapshot)
	}
	a.diffStore[a.State.Difficulty] = a.snapshot()
	a.State.Difficulty = d
	if snap, ok := a.diffStore[d]; ok {
		a.restore(snap)
	} else {
		a.State.Notes = nil
		a.State.Chains = nil
		a.State.Links = nil
		a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}}
		a.State.FlyTime = 2400
		a.State.Version = 13
		a.State.Lead = chart.DefaultOffsetMS
		a.applyLead()
	}
	a.State.Selected = nil
	a.clip = nil
	a.hasPending = false
	a.pendingSrc = ""
	a.slideStart = nil
	a.hasSlidePos = false
	a.drag = nil
	a.hold = nil
	a.bpmDrag = nil
	a.speedDrag = nil
	a.hoverLinks = nil
	a.hoverTip = ""
	a.engineSetNotes()
}

// execMenuCommand 执行菜单项命令：编辑类已接入，文件类走 P7 原生文件外壳。
func (a *App) execMenuCommand(cmd string) {
	switch cmd {
	case "copy":
		a.copySelection()
	case "paste":
		a.pasteClipboard()
	case "undo":
		a.Undo()
	case "redo":
		a.Redo()
	case "github":
		a.openGithub()
	case "new":
		a.cmdNew()
	case "select":
		a.openSelectScreen()
	case "import":
		a.cmdImport()
	case "open":
		a.cmdOpenProject()
	case "save":
		a.cmdSaveProject()
	case "export":
		a.cmdExportRB()
	case "song":
		a.openSongDialog()
	case "cover":
		a.openCoverDialog()
	}
}

const githubURL = "https://github.com/LingFeng-bbben/rb-editor"

var procShellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

// openGithub 用系统默认浏览器打开项目仓库。
func (a *App) openGithub() {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(githubURL)
	if r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, 1); r <= 32 {
		win32.MessageBox(0, "无法打开浏览器："+githubURL, "RB谱面编辑器", 0x00000030)
	}
}
