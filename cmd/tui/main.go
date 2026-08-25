package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/atoml-ai/edgeag/pkg/agentcore"
	"github.com/atoml-ai/edgeag/internal/config"
	"github.com/atoml-ai/edgeag/internal/tools"
	"github.com/atoml-ai/edgeag/internal/workspace"
)

// 运行模式
type runMode string

const (
	modeDirect runMode = "direct" // 直连 ProxyClaw (port 20060)
	modeServer runMode = "server" // 通过 AI Assistant HTTP 服务 (port 20070)
)

var (
	// 直连模式参数
	proxyclawURL string
	token        string
	maxTurns     int
	edition      string
	allowWrite   bool
	sessionIDFlag string

	// 工作目录参数
	workspacePath string
	workspaceShort string
	userCwd       string
	modelName     string

	// 向后兼容
	serverURL string
)

func init() {
	flag.StringVar(&proxyclawURL, "proxyclaw-url", "http://127.0.0.1:20060", "ProxyClaw service URL (direct mode)")
	flag.StringVar(&token, "token", "", "Bearer token (optional for local mode)")
	flag.IntVar(&maxTurns, "max-turns", 30, "Max agent turns")
	flag.StringVar(&edition, "edition", "personal", "Edition: personal/team")
	flag.BoolVar(&allowWrite, "allow-write", true, "Allow write tools with confirmation")
	flag.StringVar(&workspacePath, "workspace", "", "Workspace directory (default: current directory)")
	flag.StringVar(&workspaceShort, "w", "", "Workspace directory (short for -workspace)")
	flag.StringVar(&userCwd, "cwd", "", "User's current working directory (for resolving relative paths)")
	flag.StringVar(&modelName, "model", "", "Model name (empty = server default)")
	flag.StringVar(&sessionIDFlag, "session", "", "Resume a saved session by ID")
	flag.StringVar(&serverURL, "server", "", "Deprecated: AI Assistant server URL (backward compat)")
}

func main() {
	flag.Parse()

	// 处理 -w 简写参数
	if workspaceShort != "" {
		workspacePath = workspaceShort
	}

	// 未指定工作目录时，使用当前目录
	if workspacePath == "" {
		cwd, err := os.Getwd()
		if err == nil {
			workspacePath = cwd
		} else {
			workspacePath = filepath.Join(os.Getenv("HOME"), ".ai-assistant", "workspaces")
		}
	}

	// 展开 ~ 为用户主目录
	workspacePath = tools.ExpandPath(workspacePath)

	// 将相对路径转换为绝对路径
	if workspacePath != "" && !filepath.IsAbs(workspacePath) {
		// 优先使用 -cwd 参数指定的目录，否则使用当前目录
		baseDir := userCwd
		if baseDir == "" {
			cwd, err := os.Getwd()
			if err == nil {
				baseDir = cwd
			}
		}
		if baseDir != "" {
			workspacePath = filepath.Join(baseDir, workspacePath)
		}
	}

	// 从磁盘加载配置
	configPath := config.DefaultConfigPath()
	cfgManager := config.NewManager(configPath)
	if err := cfgManager.Load(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: load config: %v\n", err)
	}
	diskCfg := cfgManager.Get()

	// 命令行参数 > 配置文件 > 默认值
	if proxyclawURL == "http://127.0.0.1:20060" && diskCfg != nil && diskCfg.ProxyClaw.URL != "" {
		proxyclawURL = diskCfg.ProxyClaw.URL
	}
	if token == "" && diskCfg != nil && diskCfg.ProxyClaw.APIKey != "" {
		token = diskCfg.ProxyClaw.APIKey
	}
	if modelName == "" && diskCfg != nil && diskCfg.Agent.DefaultModel != "" {
		modelName = diskCfg.Agent.DefaultModel
	}
	if maxTurns == 30 && diskCfg != nil && diskCfg.Agent.MaxTurns > 0 {
		maxTurns = diskCfg.Agent.MaxTurns
	}

	var mode runMode
	if serverURL != "" {
		mode = modeServer
	} else {
		mode = modeDirect
	}

	// 确保工作目录存在
	if err := os.MkdirAll(workspacePath, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "warning: create workspace: %v\n", err)
	}

	client := NewAgentClient(serverURL)
	m := newModel(client, mode, workspacePath, modelName, token)
	m.configManager = cfgManager // 注入配置管理器，用于保存
	p := tea.NewProgram(m, tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v", err)
		os.Exit(1)
	}
}

type line struct {
	text  string
	style string // "user", "ai", "tool", "info", "error", "warn", "welcome", "session"
	ts    time.Time
}

type permissionPrompt struct {
	confirmID string
	toolName  string
	input     string
}

// agentMode agent运行模式
type agentMode string

const (
	modeBuild agentMode = "build" // 构建模式：允许执行所有工具
	modePlan  agentMode = "plan"  // 计划模式：只读，禁止写操作
)

// slashCommand 斜杠命令定义
type slashCommand struct {
	name        string
	description string
	aliases     []string
}

// availableCommands 可用的斜杠命令列表（一级菜单：常用命令）
var availableCommands = []slashCommand{
	{name: "/help", description: "Show this help", aliases: []string{"/h"}},
	{name: "/start", description: "Start session", aliases: []string{}},
	{name: "/new", description: "Restart session", aliases: []string{}},
	{name: "/sessions", description: "Switch session", aliases: []string{}},
	{name: "/plan", description: "Switch to Plan mode", aliases: []string{}},
	{name: "/build", description: "Switch to Build mode", aliases: []string{}},
	{name: "/theme", description: "Switch color theme", aliases: []string{}},
	{name: "/config", description: "Configuration wizard", aliases: []string{}},
	{name: "/status", description: "Show current config", aliases: []string{}},
	{name: "/quit", description: "Exit", aliases: []string{"/q"}},
}

// advancedCommands 高级命令列表（二级菜单）
var advancedCommands = []slashCommand{
	{name: "//clear", description: "Clear screen", aliases: []string{}},
	{name: "//mode", description: "Switch run mode", aliases: []string{}},
	{name: "//model", description: "Set model name", aliases: []string{}},
	{name: "//pipeline", description: "Switch pipeline (list or <id>)", aliases: []string{}},
	{name: "//workspace", description: "Set workspace dir", aliases: []string{"//workspaces"}},
	{name: "//endpoint", description: "Set API endpoint URL", aliases: []string{}},
	{name: "//api-key", description: "Set API key", aliases: []string{}},
	{name: "//resume", description: "Resume saved session", aliases: []string{}},
	{name: "//undo", description: "Undo last message", aliases: []string{}},
	{name: "//redo", description: "Redo undone message", aliases: []string{}},
}

// showAdvanced 是否显示高级命令
var showAdvanced bool

// completionState 自动补全状态
type completionState struct {
	active    bool
	filtered  []slashCommand
	selected  int
	prefix    string
}

// fileRefState 文件引用状态
type fileRefState struct {
	active    bool
	files     []string // 匹配的文件路径
	selected  int
	prefix    string   // @后面的搜索前缀
	query     string   // 完整的搜索词
	startPos  int      // @在输入中的起始位置
}

// fileMatch 文件搜索结果
type fileMatch struct {
	path    string
	score   int
}

// sessionPickerState 会话选择器状态
type sessionPickerState struct {
	active   bool
	sessions []savedSession
	selected int
}

// historyState 历史记录状态（用于Undo/Redo）
type historyState struct {
	undoStack []historySnapshot // 撤销栈
	redoStack []historySnapshot // 重做栈
}

// themePickerState 主题选择器状态
type themePickerState struct {
	active   bool
	themes   []theme
	selected int
}

// collapsedState 折叠状态
type collapsedState struct {
	collapsed map[int]bool // 行号 -> 是否折叠
}

// historySnapshot 历史快照
type historySnapshot struct {
	lines    []line
	sessionID string
}

// theme 主题定义
type theme struct {
	Name         string
	Background   string
	Foreground   string
	Accent       string
	UserColor    string
	AIColor      string
	ToolColor    string
	InfoColor    string
	ErrorColor   string
	WarnColor    string
	BorderColor  string
	InputBg      string // 输入框背景色
	InputFg      string // 输入框前景色
	PromptColor  string // 提示符颜色
	HeaderBg     string // 头部背景色
	HeaderFg     string // 头部前景色
}

// 预设主题
var themes = map[string]theme{
	"default": {
		Name:        "Default",
		Background:  "15",
		Foreground:  "0",
		Accent:      "55",
		UserColor:   "28",
		AIColor:     "130",
		ToolColor:   "24",
		InfoColor:   "238",
		ErrorColor:  "124",
		WarnColor:   "130",
		BorderColor: "61",
		InputBg:     "252",
		InputFg:     "0",
		PromptColor: "55",
		HeaderBg:    "55",
		HeaderFg:    "15",
	},
	"dark": {
		Name:        "Dark",
		Background:  "0",
		Foreground:  "15",
		Accent:      "12",
		UserColor:   "10",
		AIColor:     "11",
		ToolColor:   "12",
		InfoColor:   "8",
		ErrorColor:  "9",
		WarnColor:   "11",
		BorderColor: "12",
		InputBg:     "235",
		InputFg:     "15",
		PromptColor: "12",
		HeaderBg:    "12",
		HeaderFg:    "0",
	},
	"light": {
		Name:        "Light",
		Background:  "15",
		Foreground:  "0",
		Accent:      "4",
		UserColor:   "2",
		AIColor:     "1",
		ToolColor:   "4",
		InfoColor:   "8",
		ErrorColor:  "1",
		WarnColor:   "3",
		BorderColor: "4",
		InputBg:     "7",
		InputFg:     "0",
		PromptColor: "4",
		HeaderBg:    "4",
		HeaderFg:    "15",
	},
	"monokai": {
		Name:        "Monokai",
		Background:  "234",
		Foreground:  "252",
		Accent:      "197",
		UserColor:   "114",
		AIColor:     "180",
		ToolColor:   "81",
		InfoColor:   "243",
		ErrorColor:  "197",
		WarnColor:   "180",
		BorderColor: "241",
		InputBg:     "236",
		InputFg:     "252",
		PromptColor: "197",
		HeaderBg:    "197",
		HeaderFg:    "234",
	},
	"solarized": {
		Name:        "Solarized",
		Background:  "234",
		Foreground:  "252",
		Accent:      "33",
		UserColor:   "76",
		AIColor:     "178",
		ToolColor:   "109",
		InfoColor:   "243",
		ErrorColor:  "167",
		WarnColor:   "178",
		BorderColor: "33",
		InputBg:     "235",
		InputFg:     "252",
		PromptColor: "33",
		HeaderBg:    "33",
		HeaderFg:    "15",
	},
	"catppuccin": {
		Name:        "Catppuccin Mocha",
		Background:  "235",  // #1e1e2e
		Foreground:  "252",  // #cdd6f4
		Accent:      "141",  // #cba6f7 (Mauve)
		UserColor:   "114",  // #a6e3a1 (Green)
		AIColor:     "252",  // #cdd6f4 (Text)
		ToolColor:   "111",  // #89b4fa (Blue)
		InfoColor:   "245",  // #a6adc8 (Subtext0)
		ErrorColor:  "204",  // #f38ba8 (Red)
		WarnColor:   "229",  // #f9e2af (Yellow)
		BorderColor: "116",  // #94e2d5 (Teal)
		InputBg:     "237",  // #313244 (Surface0)
		InputFg:     "252",  // #cdd6f4 (Text)
		PromptColor: "141",  // #cba6f7 (Mauve)
		HeaderBg:    "239",  // #45475a (Surface1)
		HeaderFg:    "252",  // #cdd6f4 (Text)
	},
}

type model struct {
	// 模式与配置
	mode        runMode
	config      tuiConfig
	client      *AgentClient // server 模式使用
	configManager *config.Manager // 配置持久化

	// direct 模式 Agent 组件
	agent     *agentcore.Agent
	backend   *agentcore.HTTPBackend
	confirmCh <-chan agentcore.ConfirmRequest
	resultCh  chan<- agentcore.ConfirmResult
	events    chan agentcore.AgentEvent

	// UI 状态
	lines       []line
	input       string
	cursor      int
	width       int
	height      int
	err         error

	running      bool
	spinnerFrame int  // animated spinner frame index while agent is working
	paused       bool // true when agent ended (max turns / normal end) but session history is still intact
	lastRoute  struct {
		backend string
		model   string
	}
	proxyMeta  *agentcore.ProxyExecutionMeta // ProxyClaw 流水线执行元数据（标准 LLM 后端为 nil）
	confirmReq *permissionPrompt
	confirmBuf string

	// Agent 模式
	agentMode agentMode // build 或 plan

	// 自动补全状态
	completion completionState

	// 文件引用状态
	fileRef fileRefState

	// 会话选择器状态
	sessionPicker sessionPickerState

	// 历史记录状态（Undo/Redo）
	history historyState

	// 当前主题
	currentTheme theme

	// 主题选择器状态
	themePicker themePickerState

	// 折叠状态
	collapsed collapsedState

	// 滚动状态
	scrollOffset    int  // 用户手动滚动的偏移量（0 = 自动滚动到最新）
	scrollLocked    bool // 是否锁定自动滚动（用户手动滚动时为true）

	// server 模式状态
	sessionID string
	token     string
	sseEvents <-chan AgentEvent
	sseErr    <-chan error

	quitting   bool
	done       bool
	configStep *configStepState // 配置向导当前步骤
}

// tuiConfig TUI 可调配置
type tuiConfig struct {
	proxyclawURL string
	model        string
	workspace    string
	token        string
	maxTurns     int
	edition      string
	allowWrite   bool
}

func defaultConfig() tuiConfig {
	home, _ := os.UserHomeDir()
	defaultWorkspace := filepath.Join(home, ".ai-assistant", "workspaces")
	return tuiConfig{
		proxyclawURL: "http://127.0.0.1:20060",
		model:        "",
		workspace:    defaultWorkspace,
		token:        "",
		maxTurns:     30,
		edition:      "personal",
		allowWrite:   true,
	}
}

func newModel(client *AgentClient, mode runMode, ws, mdl, tkn string) model {
	cfg := defaultConfig()
	cfg.proxyclawURL = proxyclawURL
	cfg.workspace = ws
	cfg.model = mdl
	cfg.token = tkn

	m := model{
		mode:      mode,
		config:    cfg,
		client:    client,
		agentMode: modeBuild,
		currentTheme: themes["catppuccin"],
		collapsed: collapsedState{
			collapsed: make(map[int]bool),
		},
		lines: []line{
			{text: "welcome", style: "welcome"},
			{text: "session_init", style: "session"},
		},
	}

	if mode == modeDirect {
		m.initDirectAgent()
	}

	// 如果指定了 session ID，自动恢复
	if sessionIDFlag != "" {
		sess, err := loadSession(sessionIDFlag)
		if err != nil {
			m.lines = append(m.lines, line{text: fmt.Sprintf("Session not found: %s", sessionIDFlag), style: "error"})
		} else {
			m.lines = sess.Messages
			m.sessionID = sess.ID
			m.addLine(fmt.Sprintf("session_resume:%s:%d", sess.ID[:12], len(sess.Messages)), "session")
		}
	}

	return m
}

// initDirectAgent 初始化直连模式的 Agent
func (m *model) initDirectAgent() {
	// 确保工作目录存在
	if err := os.MkdirAll(m.config.workspace, 0o755); err != nil {
		m.addLine(fmt.Sprintf("Warning: cannot create workspace: %v", err), "error")
	}

	backend := agentcore.NewHTTPBackend(agentcore.HTTPBackendConfig{
		BaseURL: m.config.proxyclawURL,
		Token:   m.config.token,
		Model:   m.config.model,
	})
	backend.SetLogFunc(func(format string, args ...any) {
		Logf("debug", "DEBUG", "[http] "+format, args...)
	})
	m.backend = backend

	registry := tools.NewToolRegistry(m.config.workspace)
	policy := agentcore.NewPermissionPolicy([]string{"write", "edit", "bash"})

	opts := agentcore.AgentOptions{
		MaxTurns: m.config.maxTurns,
		Model:    m.config.model,
	}
	runtime := &agentcore.RuntimeConfig{Timeout: 10 * time.Minute}
	agent := agentcore.NewAgent(backend, registry, opts, policy, runtime)

	if m.config.allowWrite && m.config.edition == "personal" {
		agent.SetAutoDeny(false)
	} else {
		agent.SetAutoDeny(true)
	}

	// 加载工作目录上下文
	wsCtx := loadWorkspaceContext(m.config.workspace)
	if wsCtx != nil {
		agent.SetWorkspaceContext(wsCtx)
	}

	m.agent = agent
	m.confirmCh = agent.ConfirmChannel()
	m.resultCh = agent.ResultChannel()
	m.events = agent.Subscribe()
}

// loadWorkspaceContext 加载工作目录上下文（复用 handler 逻辑）
func loadWorkspaceContext(workspacePath string) *agentcore.WorkspaceContext {
	absPath, err := filepath.Abs(workspacePath)
	if err != nil {
		return nil
	}

	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return nil
	}

	ctx := &agentcore.WorkspaceContext{
		Path: absPath,
		Name: filepath.Base(absPath),
	}

	scanner := workspace.NewScanner()
	files, err := scanner.Scan(absPath)
	if err == nil {
		ctx.Files = files
	}

	gitInfo, err := workspace.GetGitInfo(absPath)
	if err == nil && gitInfo != nil {
		ctx.GitBranch = gitInfo.Branch
		ctx.GitDirty = gitInfo.IsDirty
	}

	return ctx
}

func (m model) Init() tea.Cmd {
	// 如果指定了 session，已经在 newModel 中恢复，直接开始监听
	if m.sessionID != "" {
		return tea.Batch(m.watchEventsLoop(), m.watchPermissionsLoop())
	}

	// 配置完整时自动启动新 session
	if m.config.proxyclawURL != "" {
		return func() tea.Msg { return startSessionMsg{} }
	}

	// 配置不完整，等待用户输入
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case scrollMsg:
		// 新消息到达时，如果用户没有手动滚动，则自动滚动到底部
		if !m.scrollLocked {
			m.scrollOffset = 0
		}
		return m, nil

	case tea.MouseMsg:
		// 鼠标滚轮滚动
		if msg.Type == tea.MouseWheelUp {
			m.scrollLocked = true
			m.scrollOffset += 3
			// 计算最大可滚动行数
			reservedBottom := 8
			if m.confirmReq != nil {
				reservedBottom += 5
			}
			if !m.running {
				reservedBottom -= 1
			}
			availHeight := m.height - reservedBottom
			if availHeight < 3 {
				availHeight = 3
			}
			maxScroll := len(m.lines) - availHeight
			if maxScroll < 0 {
				maxScroll = 0
			}
			if m.scrollOffset > maxScroll {
				m.scrollOffset = maxScroll
			}
			Logf("debug", "SCROLL", "wheel up: offset=%d locked=%v lines=%d", m.scrollOffset, m.scrollLocked, len(m.lines))
			return m, nil
		}
		if msg.Type == tea.MouseWheelDown {
			m.scrollOffset -= 3
			if m.scrollOffset <= 0 {
				m.scrollOffset = 0
				m.scrollLocked = false
			}
			Logf("debug", "SCROLL", "wheel down: offset=%d locked=%v", m.scrollOffset, m.scrollLocked)
			return m, nil
		}
		return m, nil

	case tea.KeyMsg:
		// 权限确认模式下，输入定向到 confirmBuf
		inputBuf, cursor := m.activeInput()

		switch msg.String() {
		case "ctrl+c", "esc":
			// 如果主题选择器激活，先取消
			if m.themePicker.active {
				m.cancelThemePicker()
				return m, nil
			}
			// 如果会话选择器激活，先取消
			if m.sessionPicker.active {
				m.cancelSessionPicker()
				return m, nil
			}
			// 如果文件引用激活，先取消
			if m.fileRef.active {
				m.cancelFileRef()
				return m, nil
			}
			// 如果自动补全激活，先取消补全
			if m.completion.active {
				m.cancelCompletion()
				return m, nil
			}
			if m.running {
				m.running = false
				m.addLine("Disconnecting...", "info")
				return m, nil
			}
			m.quitting = true
			if m.sessionID != "" {
				m.client.CloseSession(m.sessionID)
			}
			if m.agent != nil {
				m.agent.Unsubscribe(m.events)
			}
			CloseLogs()
			return m, tea.Quit

		case "pgup":
			// PageUp: 向上滚动一页
			m.scrollLocked = true
			m.scrollOffset += 10
			// 计算最大可滚动行数
			reservedBottom := 8
			if m.confirmReq != nil {
				reservedBottom += 5
			}
			if !m.running {
				reservedBottom -= 1
			}
			availHeight := m.height - reservedBottom
			if availHeight < 3 {
				availHeight = 3
			}
			maxScroll := len(m.lines) - availHeight
			if maxScroll < 0 {
				maxScroll = 0
			}
			if m.scrollOffset > maxScroll {
				m.scrollOffset = maxScroll
			}
			Logf("debug", "SCROLL", "pgup: offset=%d locked=%v lines=%d avail=%d", m.scrollOffset, m.scrollLocked, len(m.lines), availHeight)
			return m, nil

		case "pgdown":
			// PageDown: 向下滚动一页
			m.scrollOffset -= 10
			if m.scrollOffset <= 0 {
				m.scrollOffset = 0
				m.scrollLocked = false
			}
			Logf("debug", "SCROLL", "pgdown: offset=%d locked=%v", m.scrollOffset, m.scrollLocked)
			return m, nil

		case "home", "ctrl+up":
			// Home: 滚动到顶部
			m.scrollLocked = true
			reservedBottom := 8
			if m.confirmReq != nil {
				reservedBottom += 5
			}
			if !m.running {
				reservedBottom -= 1
			}
			availHeight := m.height - reservedBottom
			if availHeight < 3 {
				availHeight = 3
			}
			m.scrollOffset = len(m.lines) - availHeight
			if m.scrollOffset < 0 {
				m.scrollOffset = 0
			}
			Logf("debug", "SCROLL", "home: offset=%d locked=%v lines=%d", m.scrollOffset, m.scrollLocked, len(m.lines))
			return m, nil

		case "end", "ctrl+down":
			// End: 滚动到底部
			m.scrollOffset = 0
			m.scrollLocked = false
			Logf("debug", "SCROLL", "end: offset=%d locked=%v", m.scrollOffset, m.scrollLocked)
			return m, nil

		case "ctrl+f":
			// Ctrl+F: 切换当前行的折叠状态
			if !m.completion.active && !m.fileRef.active && !m.sessionPicker.active && !m.themePicker.active {
				// 计算当前光标所在的行
				visibleLines := m.height - 10
				if visibleLines < 1 {
					visibleLines = 1
				}
				currentLineIdx := len(m.lines) - visibleLines + m.scrollOffset
				if currentLineIdx >= 0 && currentLineIdx < len(m.lines) {
					m.toggleCollapse(currentLineIdx)
				}
			}
			return m, nil

		case "tab":
			// Tab键：主题选择、会话选择、文件引用或命令补全
			if m.themePicker.active {
				m.acceptThemePicker()
				return m, nil
			} else if m.sessionPicker.active {
				m.acceptSessionPicker()
				return m, nil
			} else if m.fileRef.active {
				m.acceptFileRef()
			} else if m.completion.active {
				m.acceptCompletion()
			} else if strings.HasPrefix(m.input, "/") {
				m.startCompletion()
			} else if !m.running && m.confirmReq == nil && m.configStep == nil {
				// 非运行状态下，Tab切换Plan/Build模式
				if m.agentMode == modeBuild {
					m.agentMode = modePlan
					if m.agent != nil {
						m.agent.SetAutoDeny(true)
					}
					m.addLine("Switched to Plan mode (read-only)", "info")
				} else {
					m.agentMode = modeBuild
					if m.agent != nil && m.config.allowWrite && m.config.edition == "personal" {
						m.agent.SetAutoDeny(false)
					}
					m.addLine("Switched to Build mode (full access)", "info")
				}
			}
			return m, nil

		case "up":
			// 上箭头：在主题选择/会话选择/补全/文件引用模式下循环选择
			if m.themePicker.active {
				m.cycleThemePicker(-1)
				return m, nil
			}
			if m.sessionPicker.active {
				m.cycleSessionPicker(-1)
				return m, nil
			}
			if m.fileRef.active {
				m.cycleFileRef(-1)
				return m, nil
			}
			if m.completion.active {
				m.cycleCompletion(-1)
				return m, nil
			}
			// 否则正常移动光标
			if *cursor > 0 {
				_, size := utf8.DecodeLastRuneInString((*inputBuf)[:*cursor])
				*cursor -= size
			}
			return m, nil

		case "down":
			// 下箭头：在主题选择/会话选择/补全/文件引用模式下循环选择
			if m.themePicker.active {
				m.cycleThemePicker(1)
				return m, nil
			}
			if m.sessionPicker.active {
				m.cycleSessionPicker(1)
				return m, nil
			}
			if m.fileRef.active {
				m.cycleFileRef(1)
				return m, nil
			}
			if m.completion.active {
				m.cycleCompletion(1)
				return m, nil
			}
			// 否则正常移动光标
			if *cursor < len(*inputBuf) {
				_, size := utf8.DecodeRuneInString((*inputBuf)[*cursor:])
				*cursor += size
			}
			return m, nil

		case "enter":
			// 如果主题选择器激活，接受主题选择
			if m.themePicker.active {
				return m, m.acceptThemePicker()
			}
			// 如果会话选择器激活，接受会话选择
			if m.sessionPicker.active {
				return m, m.acceptSessionPicker()
			}
			// 如果文件引用激活，接受文件引用
			if m.fileRef.active {
				m.acceptFileRef()
				return m, nil
			}
			// 如果补全激活，接受补全
			if m.completion.active {
				m.acceptCompletion()
				return m, nil
			}
			return m.handleEnter()

		case "shift+enter":
			// Shift+Enter: 插入换行符
			*inputBuf = (*inputBuf)[:*cursor] + "\n" + (*inputBuf)[*cursor:]
			*cursor += 1
			return m, nil

		case "backspace":
			if *cursor > 0 {
				_, size := utf8.DecodeLastRuneInString((*inputBuf)[:*cursor])
				*inputBuf = (*inputBuf)[:*cursor-size] + (*inputBuf)[*cursor:]
				*cursor -= size
				// 输入变化后更新补全列表
				if m.completion.active {
					if strings.HasPrefix(*inputBuf, "/") {
						m.completion.filtered = filterCommands(*inputBuf)
						m.completion.selected = 0
						if len(m.completion.filtered) == 0 {
							m.completion.active = false
						}
					} else {
						m.completion.active = false
					}
				}
			}
			return m, nil

		case "left", "ctrl+b":
			if *cursor > 0 {
				_, size := utf8.DecodeLastRuneInString((*inputBuf)[:*cursor])
				*cursor -= size
			}
			return m, nil

		case "right":
			if *cursor < len(*inputBuf) {
				_, size := utf8.DecodeRuneInString((*inputBuf)[*cursor:])
				*cursor += size
			}
			return m, nil

		default:
			ch := ""
			if len(msg.Runes) > 0 {
				ch = string(msg.Runes)
			} else if s := msg.String(); len(s) == 1 {
				ch = s
			}
			if ch != "" {
				*inputBuf = (*inputBuf)[:*cursor] + ch + (*inputBuf)[*cursor:]
				*cursor += len(ch)
				
				// 输入@时触发文件引用
				if ch == "@" {
					m.startFileRef("")
				} else if m.fileRef.active {
					// 文件引用模式下，更新搜索查询
					// 找到@后的内容作为查询
					input := *inputBuf
					atIdx := strings.LastIndex(input[:m.cursor], "@")
					if atIdx >= 0 {
						query := input[atIdx+1 : m.cursor]
						m.fileRef.files = m.searchFiles(query)
						m.fileRef.selected = 0
						m.fileRef.query = query
						if len(m.fileRef.files) == 0 {
							m.fileRef.active = false
						}
					} else {
						m.fileRef.active = false
					}
				} else if m.completion.active {
					// 已在补全模式，更新过滤列表
					if strings.HasPrefix(*inputBuf, "/") {
						m.completion.filtered = filterCommands(*inputBuf)
						m.completion.selected = 0
						if len(m.completion.filtered) == 0 {
							m.completion.active = false
						}
					} else {
						m.completion.active = false
					}
				} else if ch == "/" && *inputBuf == "/" {
					// 输入/时自动触发补全
					m.startCompletion()
				}
			}
			return m, nil
		}

	case agentEventMsg:
		m.handleAgentInternalEvent(msg.evt)
		return m, m.watchEventsLoop()

	case permissionRequestMsg:
		Logf("tool", "INFO", "permission request: id=%s tool=%s input=%s", msg.confirmID, msg.toolName, msg.input)
		m.confirmReq = &permissionPrompt{
			confirmID: msg.confirmID,
			toolName:  msg.toolName,
			input:     msg.input,
		}
		m.confirmBuf = ""
		m.cursor = 0
		return m, tea.Batch(m.watchEventsLoop(), m.watchPermissionsLoop())

	case agentErrorMsg:
		m.addLine("Error: "+msg.err.Error(), "error")
		return m, nil

	case startSessionMsg:
		if m.mode == modeDirect {
			return m.startDirectSession()
		}
		return m.startServerSession()

	case sendPromptMsg:
		prompt := string(msg)
		if prompt == "" {
			return m, nil
		}
		Agentf("user prompt: %s", prompt)
		m.addLine(prompt, "user")
		if m.mode == modeDirect {
			return m.sendDirectPrompt(prompt)
		}
		return m.sendServerPrompt(prompt)

	case confirmResultMsg:
		answer := string(msg)
		if m.confirmReq != nil {
			approved := answer == "y" || answer == "a"
			trust := answer == "a"
			Logf("tool", "INFO", "permission result: id=%s answer=%s approved=%v trust=%v",
				m.confirmReq.confirmID, answer, approved, trust)
			if m.mode == modeDirect {
				m.resultCh <- agentcore.ConfirmResult{
					ID:        m.confirmReq.confirmID,
					Approved:  approved,
					TrustTool: trust,
				}
			} else {
				m.client.SendConfirm(m.sessionID, m.confirmReq.confirmID, approved, trust)
			}
			m.addLine(fmt.Sprintf("  → %s", map[string]string{"y": "approved", "n": "denied", "a": "always allow"}[answer]), "info")
			m.confirmReq = nil
			m.confirmBuf = ""
		}
		return m, tea.Batch(m.watchEventsLoop(), m.watchPermissionsLoop())

	case tickMsg:
		if m.running {
			m.spinnerFrame = (m.spinnerFrame + 1) % len(spinnerFrames)
			return m, tickCmd()
		}
		return m, nil
	}
	return m, nil
}

// ==================== Direct Mode ====================

func (m model) startDirectSession() (tea.Model, tea.Cmd) {
	if m.agent == nil {
		m.initDirectAgent()
	}
	m.running = true
	m.addLine("session_start", "session")
	return m, tea.Batch(m.watchEventsLoop(), m.watchPermissionsLoop())
}

func (m model) sendDirectPrompt(prompt string) (tea.Model, tea.Cmd) {
	if m.agent == nil {
		m.addLine("Error: agent not initialized. Type 'start' to begin a session.", "error")
		return m, nil
	}
	go func() {
		ctx := context.Background()
		if err := m.agent.Prompt(ctx, prompt); err != nil {
			_ = err
		}
	}()
	return m, tickCmd()
}

func (m *model) handleAgentInternalEvent(evt agentcore.AgentEvent) {
	switch evt.Type {
	case agentcore.EventAgentStart:
		if evt.RouteInfo != nil {
			m.lastRoute.backend = evt.RouteInfo.Backend
			m.lastRoute.model = evt.RouteInfo.Model
		}
		m.proxyMeta = nil // 每次新请求重置，等待 EventProxyMeta 填充
		Agentf("agent start, backend=%s model=%s", m.lastRoute.backend, m.lastRoute.model)
		routeTag := formatRouteTag(m.lastRoute.backend, m.lastRoute.model)
		m.addLine("Agent thinking...  "+routeTag, "info")

	case agentcore.EventAgentEnd:
		Agentf("agent end")
		m.running = false
		m.paused = true
		// 检查 bypass（降级输出）：即使有 AI 输出也要提醒用户
		if m.proxyMeta != nil && m.proxyMeta.Bypass != "" {
			m.addLine(fmt.Sprintf("[流水线降级] 节点 %s 执行失败，使用备用输出: %s", m.proxyMeta.Bypass, m.proxyMeta.BypassReason), "warn")
			for _, nr := range m.proxyMeta.NodeResults {
				if !nr.Success {
					modelInfo := ""
					if nr.Model != "" {
						modelInfo = fmt.Sprintf(", 模型=%s", nr.Model)
					}
					m.addLine(fmt.Sprintf("  → 节点 %s/%s 执行失败%s, 耗时=%dms", nr.NodeID, nr.NodeType, modelInfo, nr.DurationMs), "error")
				}
			}
		}
		// 检查是否没有任何 AI 输出（可能 LLM 返回空内容）
		hasAIOutput := false
		for _, ln := range m.lines {
			if ln.style == "ai" || ln.style == "tool" || ln.style == "tool_result" {
				hasAIOutput = true
				break
			}
		}
		if !hasAIOutput {
			m.addLine("Agent 会话已结束，但未产生任何输出。可能原因：", "warn")
			m.addLine("  - API 地址或认证信息不正确", "warn")
			m.addLine("  - 模型不支持 function calling", "warn")
			m.addLine("  - 网络连接问题", "warn")
			// 追加 ProxyClaw 流水线诊断信息
			if m.proxyMeta != nil {
				if m.proxyMeta.Bypass != "" && m.proxyMeta.BypassReason != "" {
					m.addLine(fmt.Sprintf("  → 流水线 bypass (节点=%s): %s", m.proxyMeta.Bypass, m.proxyMeta.BypassReason), "warn")
				}
				for _, nr := range m.proxyMeta.NodeResults {
					if !nr.Success {
						modelInfo := ""
						if nr.Model != "" {
							modelInfo = fmt.Sprintf(", 模型=%s", nr.Model)
						}
						m.addLine(fmt.Sprintf("  → 节点 %s/%s 执行失败%s, 耗时=%dms", nr.NodeID, nr.NodeType, modelInfo, nr.DurationMs), "error")
					}
				}
			}
			m.addLine("请检查配置: /config 或 /status", "warn")
		}
		// pipeline 模式且有 AI 输出：回答已完整展示，不显示暂停提示，用户可直接继续输入
		if !hasAIOutput || m.proxyMeta == nil || m.proxyMeta.PipelineID == "" {
			m.addLine("Done. (session paused — type your next task, /resume to continue, or /new to start fresh)", "info")
		}

	case agentcore.EventMessageUpdate:
		if evt.Message != nil && evt.Message.Content != "" {
			if len(m.lines) > 0 && m.lines[len(m.lines)-1].style == "ai" {
				m.lines[len(m.lines)-1].text += evt.Message.Content
			} else {
				m.addLine(evt.Message.Content, "ai")
			}
		}

	case agentcore.EventToolExecutionStart:
		if evt.ToolCall != nil {
			Logf("tool", "INFO", "tool call: %s %s", evt.ToolCall.ToolName, evt.ToolCall.Input)
			m.addLine(fmt.Sprintf("  [tool] %s %s", evt.ToolCall.ToolName, evt.ToolCall.Input), "tool")
		}

	case agentcore.EventToolExecutionEnd:
		if evt.ToolResult != nil {
			content := evt.ToolResult.Content
			if len(content) > 200 {
				content = content[:200] + "..."
			}
			Logf("tool", "INFO", "tool result: %s", evt.ToolResult.Content)
			style := "tool_result"
			if evt.ToolResult.IsError {
				style = "error"
			} else if evt.ToolResult.ExitCode != nil && *evt.ToolResult.ExitCode != 0 {
				style = "warn"
			}
			toolName := evt.ToolResult.ToolName
			m.addLine(fmt.Sprintf("[%s] %s", toolName, content), style)
		}

	case agentcore.EventToolPermissionDenied:
		Logf("error", "WARN", "tool denied: %s", evt.Error)
		m.addLine(fmt.Sprintf("  [denied] %s", evt.Error), "error")

	case agentcore.EventError:
		Logf("error", "ERROR", "agent error: %s", evt.Error)
		m.running = false
		m.paused = true
		m.addLine("Error: "+evt.Error, "error")
		// 追加 ProxyClaw 流水线诊断信息（bypass、节点失败详情）
		if m.proxyMeta != nil {
			if m.proxyMeta.Bypass != "" && m.proxyMeta.BypassReason != "" {
				m.addLine(fmt.Sprintf("  → 流水线 bypass (节点=%s): %s", m.proxyMeta.Bypass, m.proxyMeta.BypassReason), "warn")
			}
			for _, nr := range m.proxyMeta.NodeResults {
				if !nr.Success {
					modelInfo := ""
					if nr.Model != "" {
						modelInfo = fmt.Sprintf(", 模型=%s", nr.Model)
					}
					m.addLine(fmt.Sprintf("  → 节点 %s/%s 执行失败%s, 耗时=%dms", nr.NodeID, nr.NodeType, modelInfo, nr.DurationMs), "error")
				}
			}
		}
		m.addLine("(session paused — type your next task, /resume to continue, or /new to start fresh)", "warn")

	case agentcore.EventLog:
		if evt.Message != nil {
			Logf("debug", "DEBUG", "%s", evt.Message.Content)
		}

	case agentcore.EventProxyMeta:
		if evt.ProxyMeta != nil {
			// 合并：SSE 元数据事件会携带完整信息，覆盖 header 阶段的不完整数据
			if m.proxyMeta != nil {
				mergeProxyMeta(m.proxyMeta, evt.ProxyMeta)
			} else {
				m.proxyMeta = evt.ProxyMeta
			}
			// 用实际执行模型覆盖 lastRoute（ProxyClaw 返回的比 agent 初始化时更准确）
			if evt.ProxyMeta.ExecutorModel != "" {
				m.lastRoute.model = evt.ProxyMeta.ExecutorModel
			}
			Agentf("proxy meta: mode=%s pipeline=%s duration_ms=%d cache=%v route=%s/%s",
				m.proxyMeta.Mode, m.proxyMeta.PipelineID,
				m.proxyMeta.PipelineDurationMs, m.proxyMeta.CacheHit,
				m.proxyMeta.RoutingStrategy, m.proxyMeta.SelectedRoute)
			Logf("debug", "DEBUG", "[proxy-meta] received: mode=%s pipeline=%s executor=%s dur=%dms cache=%v",
				m.proxyMeta.Mode, m.proxyMeta.PipelineID, m.proxyMeta.ExecutorModel,
				m.proxyMeta.PipelineDurationMs, m.proxyMeta.CacheHit)
		}
	}
}

// watchEventsLoop 持续监听 Agent 事件
func (m model) watchEventsLoop() tea.Cmd {
	return func() tea.Msg {
		for {
			evt, ok := <-m.events
			if !ok {
				return nil
			}
			return agentEventMsg{evt: evt}
		}
	}
}

// watchPermissionsLoop 持续监听权限请求
func (m model) watchPermissionsLoop() tea.Cmd {
	return func() tea.Msg {
		if m.confirmCh == nil {
			return nil
		}
		for {
			req, ok := <-m.confirmCh
			if !ok {
				return nil
			}
			return permissionRequestMsg{
				confirmID: req.ID,
				toolName:  req.ToolName,
				input:     req.Input,
			}
		}
	}
}

// ==================== Server Mode (backward compat) ====================

func (m model) startServerSession() (tea.Model, tea.Cmd) {
	m.addLine("Creating session...", "info")
	session, err := m.client.CreateSession(m.config.workspace, m.config.model)
	if err != nil {
		m.addLine("Failed: "+err.Error(), "error")
		return m, nil
	}
	m.sessionID = session.ID
	m.addLine("session_start", "session")

	m.sseEvents, m.sseErr = m.client.ListenEvents(session.ID)
	m.running = true
	return m, func() tea.Msg {
		select {
		case err, ok := <-m.sseErr:
			if !ok {
				return nil
			}
			return agentErrorMsg{err: err}
		case evt, ok := <-m.sseEvents:
			if !ok {
				return nil
			}
			return sseEventMsg{evt: evt}
		}
	}
}

func (m model) sendServerPrompt(prompt string) (tea.Model, tea.Cmd) {
	err := m.client.SendPrompt(m.sessionID, prompt, m.token)
	if err != nil {
		m.addLine("Error: "+err.Error(), "error")
	}
	return m, nil
}

func (m *model) handleSSEEvent(evt AgentEvent) {
	switch evt.Type {
	case "connected":
		m.addLine("Connected to agent.", "info")
	case "agent_start":
		if evt.Backend != "" {
			m.lastRoute.backend = evt.Backend
		}
		if evt.Model != "" {
			m.lastRoute.model = evt.Model
		}
		routeTag := formatRouteTag(m.lastRoute.backend, m.lastRoute.model)
		m.addLine("Agent thinking...  "+routeTag, "info")
	case "agent_end":
		m.running = false
		m.paused = true
		m.addLine("Done. (session paused — type your next task, /resume to continue, or /new to start fresh)", "info")
	case "message_update":
		if evt.Content != "" {
			if len(m.lines) > 0 && m.lines[len(m.lines)-1].style == "ai" {
				m.lines[len(m.lines)-1].text += evt.Content
			} else {
				m.addLine(evt.Content, "ai")
			}
		}
	case "tool_start":
		m.addLine(fmt.Sprintf("  [tool] %s %s", evt.ToolName, evt.ToolInput), "tool")
	case "tool_end":
		style := "tool_result"
		if evt.IsError {
			style = "error"
		}
		m.addLine(fmt.Sprintf("[%s] %s", evt.ToolName, evt.ToolResult), style)
	case "tool_permission_request":
		m.confirmReq = &permissionPrompt{
			confirmID: evt.ConfirmID,
			toolName:  evt.ToolName,
			input:     evt.ToolInput,
		}
		m.confirmBuf = ""
		m.cursor = 0
	case "tool_denied":
		m.addLine(fmt.Sprintf("  [denied] %s", evt.Error), "error")
	case "error":
		m.running = false
		m.paused = true
		m.addLine("Error: "+evt.Error, "error")
		m.addLine("(session paused — type your next task, /resume to continue, or /new to start fresh)", "warn")
	}
}

// ==================== Commands ====================

func (m *model) handleEnter() (tea.Model, tea.Cmd) {
	// 权限确认模式：从 confirmBuf 读取，回车提交
	if m.confirmReq != nil {
		input := strings.TrimSpace(m.confirmBuf)
		m.confirmBuf = ""
		m.cursor = 0
		switch input {
		case "y", "n", "a":
			return m, func() tea.Msg { return confirmResultMsg(input) }
		default:
			m.addLine("Please answer: y (yes), n (no), a (allow all)", "info")
			return m, nil
		}
	}

	input := strings.TrimSpace(m.input)
	m.input = ""
	m.cursor = 0

	// 配置向导输入优先
	if m.configStep != nil {
		return m.handleConfigStep(input)
	}

	// !命令：直接执行shell命令
	if strings.HasPrefix(input, "!") {
		cmdStr := strings.TrimPrefix(input, "!")
		if cmdStr == "" {
			m.addLine("Usage: !<command>", "info")
			return m, nil
		}
		return m.executeBashCommand(cmdStr)
	}

	if strings.HasPrefix(input, "/") {
		return m, m.handleCommand(input)
	}

	if !m.running && m.confirmReq == nil {
		// paused session: agent ended but conversation history is preserved
		if m.paused {
			m.running = true
			m.paused = false
			return m, func() tea.Msg { return sendPromptMsg(input) }
		}
		if input == "start" {
			return m, func() tea.Msg { return startSessionMsg{} }
		}
		m.addLine("Session not started. Type 'start' to begin.", "info")
		return m, nil
	}

	if input == "" {
		return m, nil
	}

	// 保存历史状态（用于Undo）
	m.pushHistory()

	return m, func() tea.Msg { return sendPromptMsg(input) }
}

func (m *model) handleCommand(cmd string) tea.Cmd {
	switch {
	case cmd == "/quit" || cmd == "/q":
		m.saveSession()
		m.quitting = true
		if m.sessionID != "" {
			m.client.CloseSession(m.sessionID)
		}
		if m.agent != nil {
			m.agent.Unsubscribe(m.events)
		}
		CloseLogs()
		return tea.Quit

	case cmd == "/help" || cmd == "/h":
		m.addLine("╭─ Commands ───────────────────────────────────────────────╮", "info")
		m.addLine("│ Session                                                 │", "info")
		m.addLine("│   /start     Start new session                          │", "info")
		m.addLine("│   /new       Restart session                            │", "info")
		m.addLine("│   /sessions  Switch session                             │", "info")
		m.addLine("│                                                         │", "info")
		m.addLine("│ Mode                                                    │", "info")
		m.addLine("│   /plan      Switch to Plan mode (read-only)            │", "info")
		m.addLine("│   /build     Switch to Build mode                       │", "info")
		m.addLine("│                                                         │", "info")
		m.addLine("│ Config                                                  │", "info")
		m.addLine("│   /theme     Switch color theme                         │", "info")
		m.addLine("│   /config    Configuration wizard                       │", "info")
		m.addLine("│   /status    Show current config                        │", "info")
		m.addLine("│                                                         │", "info")
		m.addLine("│   /quit      Exit                                       │", "info")
		m.addLine("╰─────────────────────────────────────────────────────────╯", "info")
		m.addLine("", "info")
		m.addLine("Advanced: //clear //mode //model //workspace //endpoint //api-key //resume //undo //redo", "info")
		m.addLine("Keys: Tab=mode  /=commands  @=files  !=shell  Ctrl+F=collapse  Shift+Enter=newline", "info")
		return nil

	case cmd == "/plan":
		m.agentMode = modePlan
		if m.agent != nil {
			m.agent.SetAutoDeny(true)
		}
		m.addLine("Switched to Plan mode (read-only). Write tools will be denied.", "info")
		return nil

	case cmd == "/build":
		m.agentMode = modeBuild
		if m.agent != nil && m.config.allowWrite && m.config.edition == "personal" {
			m.agent.SetAutoDeny(false)
		}
		m.addLine("Switched to Build mode (full access). Write tools allowed.", "info")
		return nil

	case cmd == "//undo":
		return m.undo()

	case cmd == "//redo":
		return m.redo()

	case cmd == "/theme":
		return m.startThemePicker()

	case cmd == "/start" || cmd == "/new":
		if m.sessionID != "" && m.mode == modeServer {
			m.client.CloseSession(m.sessionID)
		}
		if m.mode == modeDirect && m.agent != nil {
			m.agent.Clear()
		}
		m.running = false
		m.paused = false
		return func() tea.Msg { return startSessionMsg{} }

	case cmd == "//clear":
		m.lines = nil
		return nil

	case cmd == "//mode":
		return m.startModeWizard()

	case cmd == "/config":
		return m.startConfigWizard()

	case cmd == "/status":
		return m.showStatus()

	case strings.HasPrefix(cmd, "//model "):
		model := strings.TrimSpace(strings.TrimPrefix(cmd, "//model "))
		m.config.model = model
		if m.agent != nil {
			m.agent.SetModel(model)
		}
		if m.backend != nil {
			m.backend.SetToken(m.config.token) // refresh
		}
		m.addLine("Model set to: "+model, "info")
		return nil

	case strings.HasPrefix(cmd, "//pipeline "):
		arg := strings.TrimSpace(strings.TrimPrefix(cmd, "//pipeline "))
		if arg == "list" {
			m.addLine("Available pipelines:", "info")
			m.addLine("  coding-agent     - 独立编程助手", "info")
			m.addLine("  education-scene  - 教育场景", "info")
			m.addLine("  direct-backend   - 直连后端", "info")
			m.addLine("  aggregator-mode  - 聚合模式", "info")
			m.addLine("  pipeline-mode    - 管线模式", "info")
			m.addLine("Usage: //pipeline <id>  (e.g., //pipeline coding-agent)", "info")
			return nil
		}
		normalizedArg := arg
		for strings.HasPrefix(normalizedArg, "pipeline.") {
			normalizedArg = strings.TrimPrefix(normalizedArg, "pipeline.")
		}
		for strings.HasPrefix(normalizedArg, "pipeline_") {
			normalizedArg = strings.TrimPrefix(normalizedArg, "pipeline_")
		}
		modelName := "pipeline." + normalizedArg
		m.config.model = modelName
		if m.agent != nil {
			m.agent.Clear()
			m.agent.SetModel(modelName)
		}
		if m.backend != nil {
			m.backend.SetToken(m.config.token)
		}
		m.addLine("Pipeline set to: "+arg+" (model: "+modelName+")", "info")
		return nil

	case cmd == "//workspace" || cmd == "//workspaces":
		m.addLine("Usage: //workspace <path>  (e.g., //workspace /Users/me/project)", "info")
		return nil

	case strings.HasPrefix(cmd, "//workspace ") || strings.HasPrefix(cmd, "//workspaces "):
		ws := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(cmd, "//workspaces "), "//workspace "))
		ws = tools.ExpandPath(ws)
		if !filepath.IsAbs(ws) {
			m.addLine("Error: workspace path must be absolute (e.g., /home/user/project)", "error")
			return nil
		}
		if _, err := os.Stat(ws); os.IsNotExist(err) {
			m.addLine("Error: directory does not exist: "+ws, "error")
			return nil
		}
		m.config.workspace = ws
		if m.agent != nil {
			wsCtx := loadWorkspaceContext(ws)
			if wsCtx != nil {
				m.agent.SetWorkspaceContext(wsCtx)
			}
		}
		m.addLine("Workspace set to: "+ws, "info")
		return nil

	case strings.HasPrefix(cmd, "//endpoint "):
		url := strings.TrimSpace(strings.TrimPrefix(cmd, "//endpoint "))
		m.config.proxyclawURL = url
		m.addLine("Endpoint set to: "+url, "info")
		if m.mode == modeDirect && m.agent != nil {
			m.initDirectAgent()
			m.addLine("Agent reinitialized with new endpoint.", "info")
		}
		return nil

	case strings.HasPrefix(cmd, "//api-key "):
		t := strings.TrimSpace(strings.TrimPrefix(cmd, "//api-key "))
		m.config.token = t
		if m.backend != nil {
			m.backend.SetToken(t)
		}
		if t == "" {
			m.addLine("API Key cleared.", "info")
		} else {
			m.addLine("API Key set.", "info")
		}
		return nil

	case cmd == "//sessions":
		return m.startSessionPicker()

	case strings.HasPrefix(cmd, "//resume"):
		parts := strings.Fields(cmd)
		if len(parts) < 2 {
			// No session ID given: if current session is paused, just continue it
			if m.paused {
				m.addLine("Session resumed. Type your next task to continue.", "info")
				return nil
			}
			m.addLine("Usage: //resume <session-id>   (or just type your next task to continue the paused session)", "error")
			return nil
		}
		sess, err := loadSession(parts[1])
		if err != nil {
			m.addLine("Session not found: "+parts[1], "error")
			return nil
		}
		m.lines = sess.Messages
		m.sessionID = sess.ID
		m.running = false
		m.addLine(fmt.Sprintf("Resumed session %s (%d messages).", sess.ID[:12], len(sess.Messages)), "info")
		m.addLine("Type your next task to continue, or /new for a fresh session.", "info")
		return nil

	default:
		m.addLine("Unknown command: "+cmd+" (type /help)", "info")
		return nil
	}
}

// ==================== Mode Wizard ====================

type configStep struct {
	question string
	options  []string
	callback func(m *model, answer string)
}

var (
	modeWizardSteps = []*configStep{
		{
			question: "Select run mode:",
			options:  []string{"direct - Direct connection to ProxyClaw (recommended)", "server - Through AI Assistant HTTP service (backward compat)"},
			callback: func(m *model, answer string) {
				answer = strings.TrimSpace(strings.ToLower(answer))
				if answer == "direct" || answer == "1" || answer == "" {
					m.mode = modeDirect
					m.addLine("Mode: direct", "info")
				} else {
					m.mode = modeServer
					m.addLine("Mode: server", "info")
				}
			},
		},
	}

	configWizardSteps = []*configStep{
		{
			question: "ProxyClaw URL (default: http://127.0.0.1:20060):",
			options:  nil,
		callback: func(m *model, answer string) {
			answer = strings.TrimSpace(answer)
			if answer == "" {
				answer = "http://127.0.0.1:20060"
			}
			m.config.proxyclawURL = answer
			m.addLine(fmt.Sprintf("ProxyClaw URL: %s", m.config.proxyclawURL), "info")
		},
		},
		{
			question: "Model name (empty = pipeline direct-backend):",
			options:  nil,
		callback: func(m *model, answer string) {
			answer = strings.TrimSpace(answer)
			if answer == "" {
				answer = "pipeline.direct-backend"
			}
			m.config.model = answer
			m.addLine(fmt.Sprintf("Model: %s", m.config.model), "info")
		},
		},
		{
			question: "API Key (empty = no auth, for local ProxyClaw):",
			options:  nil,
			callback: func(m *model, answer string) {
				answer = strings.TrimSpace(answer)
				m.config.token = answer
				if answer == "" {
					m.addLine("API Key: (none)", "info")
				} else {
					m.addLine("API Key: set", "info")
				}
			},
		},
		{
			question: "Workspace directory (default: .):",
			options:  nil,
		callback: func(m *model, answer string) {
			answer = strings.TrimSpace(answer)
			if answer == "" {
				answer = "."
			}
			m.config.workspace = answer
			m.addLine(fmt.Sprintf("Workspace: %s", m.config.workspace), "info")
		},
		},
		{
			question: "Edition (personal/team):",
			options:  []string{"personal - Interactive confirmation for write tools", "team - Auto-deny write tools"},
			callback: func(m *model, answer string) {
				answer = strings.TrimSpace(strings.ToLower(answer))
				if answer == "team" || answer == "2" {
					m.config.edition = "team"
				} else {
					m.config.edition = "personal"
				}
				m.addLine(fmt.Sprintf("Edition: %s", m.config.edition), "info")
			},
		},
		{
			question: "Allow write tools? (y/n):",
			options:  []string{"y - Yes, allow write tools with confirmation", "n - No, deny all write tools"},
			callback: func(m *model, answer string) {
				answer = strings.TrimSpace(strings.ToLower(answer))
				m.config.allowWrite = answer == "y" || answer == "1" || answer == ""
				m.addLine(fmt.Sprintf("Allow write: %v", m.config.allowWrite), "info")
			},
		},
	}
)

// configStepState 配置向导当前步骤
type configStepState struct {
	steps []*configStep
	index int
}

// startModeWizard 开始模式切换向导
func (m *model) startModeWizard() tea.Cmd {
	m.configStep = &configStepState{
		steps: modeWizardSteps,
		index: 0,
	}
	step := m.configStep.steps[0]
	m.addLine(step.question, "warn")
	for i, opt := range step.options {
		m.addLine(fmt.Sprintf("  %d. %s", i+1, opt), "info")
	}
	return nil
}

// startConfigWizard 开始配置向导
func (m *model) startConfigWizard() tea.Cmd {
	m.configStep = &configStepState{
		steps: configWizardSteps,
		index: 0,
	}
	step := m.configStep.steps[0]
	m.addLine(step.question, "warn")
	return nil
}

// saveConfig 将当前配置保存到 ~/.edgeag/config.yaml
func (m *model) saveConfig() {
	if m.configManager == nil {
		m.addLine("Warning: config manager not available, not saving.", "warn")
		return
	}

	cfg := m.configManager.Get()
	if cfg == nil {
		cfg = &config.Config{}
	}

	// 更新配置
	cfg.ProxyClaw.URL = m.config.proxyclawURL
	cfg.ProxyClaw.APIKey = m.config.token
	cfg.Agent.DefaultModel = m.config.model
	cfg.Agent.MaxTurns = m.config.maxTurns

	if err := m.configManager.Update(cfg); err != nil {
		m.addLine(fmt.Sprintf("Warning: failed to save config: %v", err), "warn")
		return
	}
	m.addLine(fmt.Sprintf("Config saved to: %s", config.DefaultConfigPath()), "info")
}

// showStatus 显示当前配置
func (m *model) showStatus() tea.Cmd {
	m.addLine("=== Current Configuration ===", "info")
	m.addLine(fmt.Sprintf("  Mode:        %s", m.mode), "info")
	m.addLine(fmt.Sprintf("  ProxyClaw:   %s", m.config.proxyclawURL), "info")
	m.addLine(fmt.Sprintf("  Model:       %s", m.config.model), "info")
	m.addLine(fmt.Sprintf("  Workspace:   %s", m.config.workspace), "info")
	m.addLine(fmt.Sprintf("  Edition:     %s", m.config.edition), "info")
	m.addLine(fmt.Sprintf("  AllowWrite:  %v", m.config.allowWrite), "info")
	if m.config.token != "" {
		m.addLine("  API Key:     ****", "info")
	} else {
		m.addLine("  API Key:     (none)", "info")
	}
	m.addLine("  SessionID:   "+m.sessionID, "info")
	m.addLine("  Running:     "+fmt.Sprintf("%v", m.running), "info")
	return nil
}

// handleConfigStep 处理配置向导的输入
func (m model) handleConfigStep(input string) (tea.Model, tea.Cmd) {
	step := m.configStep.steps[m.configStep.index]
	step.callback(&m, input)
	m.configStep.index++

	if m.configStep.index >= len(m.configStep.steps) {
		// 向导完成，保存配置到磁盘
		m.configStep = nil
		m.saveConfig()
		m.agent = nil    // 使下次启动用新配置重新初始化
		m.running = false // 标记 session 已结束
		m.paused = false  // 清除暂停状态，确保 start 走 startSessionMsg
		m.addLine("Configuration complete.", "info")
		m.addLine("Type 'start' to begin session.", "info")
		return m, nil
	}

	// 显示下一步
	next := m.configStep.steps[m.configStep.index]
	m.addLine(next.question, "warn")
	for i, opt := range next.options {
		m.addLine(fmt.Sprintf("  %d. %s", i+1, opt), "info")
	}
	return m, nil
}

func (m *model) addLine(text string, style string) {
	m.lines = append(m.lines, line{text: text, style: style, ts: time.Now()})
	maxLines := 1000
	if len(m.lines) > maxLines {
		m.lines = m.lines[len(m.lines)-maxLines:]
	}
	// 自动滚动到最新消息（如果用户没有手动滚动）
	if !m.scrollLocked {
		m.scrollOffset = 0
	}
	Logf("debug", "SCROLL", "addLine: style=%s locked=%v offset=%v lines=%d", style, m.scrollLocked, m.scrollOffset, len(m.lines))
}

// activeInput 返回当前活动的输入缓冲区和光标指针。
// 权限确认模式下使用 confirmBuf，否则使用 input。
func (m *model) activeInput() (*string, *int) {
	if m.confirmReq != nil {
		return &m.confirmBuf, &m.cursor
	}
	return &m.input, &m.cursor
}

// filterCommands 根据前缀过滤命令
func filterCommands(prefix string) []slashCommand {
	// 支持 // 前缀显示高级命令
	if prefix == "//" || strings.HasPrefix(prefix, "//") {
		searchPrefix := strings.TrimPrefix(prefix, "/")
		var filtered []slashCommand
		for _, cmd := range advancedCommands {
			if strings.HasPrefix(cmd.name, "/"+searchPrefix) || strings.HasPrefix(strings.TrimPrefix(cmd.name, "/"), searchPrefix) {
				filtered = append(filtered, cmd)
			}
		}
		return filtered
	}
	
	if prefix == "" || prefix == "/" {
		return availableCommands
	}
	
	var filtered []slashCommand
	for _, cmd := range availableCommands {
		if strings.HasPrefix(cmd.name, prefix) || strings.HasPrefix(strings.TrimPrefix(cmd.name, "/"), prefix) {
			filtered = append(filtered, cmd)
		}
	}
	return filtered
}

// startCompletion 开始自动补全
func (m *model) startCompletion() {
	input := m.input
	if !strings.HasPrefix(input, "/") {
		return
	}
	prefix := input
	m.completion = completionState{
		active:   true,
		filtered: filterCommands(prefix),
		selected: 0,
		prefix:   prefix,
	}
}

// acceptCompletion 接受当前补全
func (m *model) acceptCompletion() {
	if !m.completion.active || len(m.completion.filtered) == 0 {
		return
	}
	cmd := m.completion.filtered[m.completion.selected]
	// 如果命令需要参数（如 //model, //workspace, //endpoint, //api-key），保留空格
	if cmd.name == "//model" || cmd.name == "//workspace" || cmd.name == "//endpoint" || cmd.name == "//api-key" || cmd.name == "//resume" {
		m.input = cmd.name + " "
	} else {
		m.input = cmd.name
	}
	m.cursor = len(m.input)
	m.completion.active = false
}

// cycleCompletion 循环选择补全项
func (m *model) cycleCompletion(direction int) {
	if !m.completion.active || len(m.completion.filtered) == 0 {
		return
	}
	m.completion.selected += direction
	if m.completion.selected < 0 {
		m.completion.selected = len(m.completion.filtered) - 1
	}
	if m.completion.selected >= len(m.completion.filtered) {
		m.completion.selected = 0
	}
}

// cancelCompletion 取消自动补全
func (m *model) cancelCompletion() {
	m.completion.active = false
}

// searchFiles 搜索工作目录下的文件
func (m *model) searchFiles(query string) []string {
	if query == "" {
		return nil
	}
	
	var matches []string
	workspace := m.config.workspace
	
	// 遍历工作目录
	err := filepath.Walk(workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		// 跳过隐藏目录和node_modules
		if info.IsDir() {
			name := info.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		
		// 获取相对路径
		relPath, err := filepath.Rel(workspace, path)
		if err != nil {
			return nil
		}
		
		// 简单的模糊匹配
		if fuzzyMatch(relPath, query) {
			matches = append(matches, relPath)
		}
		
		// 限制结果数量
		if len(matches) >= 20 {
			return filepath.SkipDir
		}
		return nil
	})
	
	if err != nil {
		return nil
	}
	return matches
}

// fuzzyMatch 简单的模糊匹配
func fuzzyMatch(s, query string) bool {
	s = strings.ToLower(s)
	query = strings.ToLower(query)
	
	if strings.Contains(s, query) {
		return true
	}
	
	// 检查每个字符是否按顺序出现
	qIdx := 0
	for i := 0; i < len(s) && qIdx < len(query); i++ {
		if s[i] == query[qIdx] {
			qIdx++
		}
	}
	return qIdx == len(query)
}

// startFileRef 开始文件引用
func (m *model) startFileRef(query string) {
	m.fileRef = fileRefState{
		active:   true,
		files:    m.searchFiles(query),
		selected: 0,
		prefix:   query,
		query:    query,
		startPos: len(m.input) - len(query) - 1, // @的位置
	}
}

// acceptFileRef 接受文件引用
func (m *model) acceptFileRef() {
	if !m.fileRef.active || len(m.fileRef.files) == 0 {
		return
	}
	
	filePath := m.fileRef.files[m.fileRef.selected]
	absPath := filepath.Join(m.config.workspace, filePath)
	
	// 读取文件内容
	content, err := os.ReadFile(absPath)
	if err != nil {
		m.addLine(fmt.Sprintf("Error reading file: %v", err), "error")
		m.fileRef.active = false
		return
	}
	
	// 截断过长的文件
	contentStr := string(content)
	if len(contentStr) > 2000 {
		contentStr = contentStr[:2000] + "\n... (truncated)"
	}
	
	// 替换输入中的@xxx为文件引用格式
	before := m.input[:m.fileRef.startPos]
	m.input = before + fmt.Sprintf("@%s\n```\n%s\n```", filePath, contentStr)
	m.cursor = len(m.input)
	m.fileRef.active = false
}

// cycleFileRef 循环选择文件
func (m *model) cycleFileRef(direction int) {
	if !m.fileRef.active || len(m.fileRef.files) == 0 {
		return
	}
	m.fileRef.selected += direction
	if m.fileRef.selected < 0 {
		m.fileRef.selected = len(m.fileRef.files) - 1
	}
	if m.fileRef.selected >= len(m.fileRef.files) {
		m.fileRef.selected = 0
	}
}

// cancelFileRef 取消文件引用
func (m *model) cancelFileRef() {
	m.fileRef.active = false
}

// executeBashCommand 执行bash命令
func (m *model) executeBashCommand(cmdStr string) (tea.Model, tea.Cmd) {
	m.addLine(fmt.Sprintf("$ %s", cmdStr), "user")
	
	// 在工作目录中执行命令
	cmd := exec.Command("bash", "-c", cmdStr)
	cmd.Dir = m.config.workspace
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		m.addLine(fmt.Sprintf("Error: %v", err), "error")
	}
	if len(output) > 0 {
		// 截断过长的输出
		outputStr := string(output)
		if len(outputStr) > 5000 {
			outputStr = outputStr[:5000] + "\n... (truncated)"
		}
		m.addLine(outputStr, "info")
	}
	
	return m, nil
}

// startSessionPicker 开始会话选择
func (m *model) startSessionPicker() tea.Cmd {
	sessions := listSessions()
	if len(sessions) == 0 {
		m.addLine("No saved sessions.", "info")
		return nil
	}
	m.sessionPicker = sessionPickerState{
		active:   true,
		sessions: sessions,
		selected: 0,
	}
	m.addLine("Select a session (↑/↓ to navigate, Enter to select, Esc to cancel):", "warn")
	return nil
}

// acceptSessionPicker 接受会话选择
func (m *model) acceptSessionPicker() tea.Cmd {
	if !m.sessionPicker.active || len(m.sessionPicker.sessions) == 0 {
		return nil
	}
	
	sess := m.sessionPicker.sessions[m.sessionPicker.selected]
	m.lines = sess.Messages
	m.sessionID = sess.ID
	m.running = false
	m.sessionPicker.active = false
	
	m.addLine(fmt.Sprintf("Resumed session %s (%d messages).", sess.ID[:12], len(sess.Messages)), "info")
	m.addLine("Type your next task to continue, or /new for a fresh session.", "info")
	return nil
}

// cycleSessionPicker 循环选择会话
func (m *model) cycleSessionPicker(direction int) {
	if !m.sessionPicker.active || len(m.sessionPicker.sessions) == 0 {
		return
	}
	m.sessionPicker.selected += direction
	if m.sessionPicker.selected < 0 {
		m.sessionPicker.selected = len(m.sessionPicker.sessions) - 1
	}
	if m.sessionPicker.selected >= len(m.sessionPicker.sessions) {
		m.sessionPicker.selected = 0
	}
}

// cancelSessionPicker 取消会话选择
func (m *model) cancelSessionPicker() {
	m.sessionPicker.active = false
}

// pushHistory 保存当前状态到撤销栈
func (m *model) pushHistory() {
	snapshot := historySnapshot{
		lines:     make([]line, len(m.lines)),
		sessionID: m.sessionID,
	}
	copy(snapshot.lines, m.lines)
	m.history.undoStack = append(m.history.undoStack, snapshot)
	// 清空重做栈
	m.history.redoStack = nil
	// 限制栈大小
	if len(m.history.undoStack) > 50 {
		m.history.undoStack = m.history.undoStack[1:]
	}
}

// undo 撤销操作
func (m *model) undo() tea.Cmd {
	if len(m.history.undoStack) == 0 {
		m.addLine("Nothing to undo.", "info")
		return nil
	}
	
	// 保存当前状态到重做栈
	currentSnapshot := historySnapshot{
		lines:     make([]line, len(m.lines)),
		sessionID: m.sessionID,
	}
	copy(currentSnapshot.lines, m.lines)
	m.history.redoStack = append(m.history.redoStack, currentSnapshot)
	
	// 恢复上一个状态
	snapshot := m.history.undoStack[len(m.history.undoStack)-1]
	m.history.undoStack = m.history.undoStack[:len(m.history.undoStack)-1]
	m.lines = snapshot.lines
	m.sessionID = snapshot.sessionID
	
	m.addLine("Undone.", "info")
	return nil
}

// redo 重做操作
func (m *model) redo() tea.Cmd {
	if len(m.history.redoStack) == 0 {
		m.addLine("Nothing to redo.", "info")
		return nil
	}
	
	// 保存当前状态到撤销栈
	currentSnapshot := historySnapshot{
		lines:     make([]line, len(m.lines)),
		sessionID: m.sessionID,
	}
	copy(currentSnapshot.lines, m.lines)
	m.history.undoStack = append(m.history.undoStack, currentSnapshot)
	
	// 恢复下一个状态
	snapshot := m.history.redoStack[len(m.history.redoStack)-1]
	m.history.redoStack = m.history.redoStack[:len(m.history.redoStack)-1]
	m.lines = snapshot.lines
	m.sessionID = snapshot.sessionID
	
	m.addLine("Redone.", "info")
	return nil
}

// startThemePicker 开始主题选择
func (m *model) startThemePicker() tea.Cmd {
	var themeList []theme
	for _, t := range themes {
		themeList = append(themeList, t)
	}
	m.themePicker = themePickerState{
		active:   true,
		themes:   themeList,
		selected: 0,
	}
	m.addLine("Select a theme (↑/↓ to navigate, Enter to select, Esc to cancel):", "warn")
	return nil
}

// acceptThemePicker 接受主题选择
func (m *model) acceptThemePicker() tea.Cmd {
	if !m.themePicker.active || len(m.themePicker.themes) == 0 {
		return nil
	}
	
	m.currentTheme = m.themePicker.themes[m.themePicker.selected]
	m.themePicker.active = false
	
	m.addLine(fmt.Sprintf("Theme: %s", m.currentTheme.Name), "info")
	return nil
}

// cycleThemePicker 循环选择主题
func (m *model) cycleThemePicker(direction int) {
	if !m.themePicker.active || len(m.themePicker.themes) == 0 {
		return
	}
	m.themePicker.selected += direction
	if m.themePicker.selected < 0 {
		m.themePicker.selected = len(m.themePicker.themes) - 1
	}
	if m.themePicker.selected >= len(m.themePicker.themes) {
		m.themePicker.selected = 0
	}
}

// cancelThemePicker 取消主题选择
func (m *model) cancelThemePicker() {
	m.themePicker.active = false
}

// toggleCollapse 切换指定行的折叠状态
func (m *model) toggleCollapse(lineIdx int) {
	if m.collapsed.collapsed[lineIdx] {
		delete(m.collapsed.collapsed, lineIdx)
	} else {
		m.collapsed.collapsed[lineIdx] = true
	}
}

// isCollapsed 检查指定行是否折叠
func (m *model) isCollapsed(lineIdx int) bool {
	return m.collapsed.collapsed[lineIdx]
}

// formatRouteTag 格式化后端+模型信息标签
func formatRouteTag(backend, model string) string {
	if backend == "" && model == "" {
		return ""
	}
	shortBackend := backend
	if strings.Contains(shortBackend, " ") {
		shortBackend = shortBackend[:strings.Index(shortBackend, " ")]
	}
	return fmt.Sprintf("[%s/%s]", shortBackend, model)
}

// mergeProxyMeta 合并两次 ProxyClaw 元数据（header 阶段 → SSE 元数据事件阶段）。
// SSE 事件携带更完整的信息，非零值覆盖旧值。
func mergeProxyMeta(dst, src *agentcore.ProxyExecutionMeta) {
	if src.Mode != "" {
		dst.Mode = src.Mode
	}
	if src.PipelineID != "" {
		dst.PipelineID = src.PipelineID
	}
	if src.PipelineDurationMs > 0 {
		dst.PipelineDurationMs = src.PipelineDurationMs
	}
	if src.ExecutorModel != "" {
		dst.ExecutorModel = src.ExecutorModel
	}
	if src.BackendID != "" {
		dst.BackendID = src.BackendID
	}
	if src.AuditorModel != "" {
		dst.AuditorModel = src.AuditorModel
	}
	if src.OptimizerModel != "" {
		dst.OptimizerModel = src.OptimizerModel
	}
	if src.CacheHit {
		dst.CacheHit = src.CacheHit
	}
	if src.Bypass != "" {
		dst.Bypass = src.Bypass
	}
	if src.BypassReason != "" {
		dst.BypassReason = src.BypassReason
	}
	if src.AuditPassed != nil {
		dst.AuditPassed = src.AuditPassed
	}
	if src.AuditScore != nil {
		dst.AuditScore = src.AuditScore
	}
	if src.SelectedRoute != "" {
		dst.SelectedRoute = src.SelectedRoute
	}
	if src.RoutingStrategy != "" {
		dst.RoutingStrategy = src.RoutingStrategy
	}
	if src.LastNode != "" {
		dst.LastNode = src.LastNode
	}
	if len(src.NodeResults) > 0 {
		dst.NodeResults = src.NodeResults
	}
}

// ==================== Session Persistence ====================

// savedSession 保存的会话记录
type savedSession struct {
	ID        string    `json:"id"`
	Model     string    `json:"model"`
	Workspace string    `json:"workspace"`
	Messages  []line    `json:"messages"`
	CreatedAt time.Time `json:"created_at"`
}

// sessionsDir 会话保存目录
func sessionsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".tui-sessions"
	}
	return filepath.Join(home, ".ai-assistant", "tui-sessions")
}

// saveSession 保存当前会话到文件
func (m *model) saveSession() {
	if m.sessionID == "" || len(m.lines) == 0 {
		return
	}
	dir := sessionsDir()
	os.MkdirAll(dir, 0o755)

	sess := savedSession{
		ID:        m.sessionID,
		Model:     m.config.model,
		Workspace: m.config.workspace,
		Messages:  m.lines,
		CreatedAt: time.Now(),
	}

	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return
	}

	path := filepath.Join(dir, fmt.Sprintf("%s.json", m.sessionID))
	os.WriteFile(path, data, 0o644)
}

// listSessions 列出所有保存的会话
func listSessions() []savedSession {
	dir := sessionsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var sessions []savedSession
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var sess savedSession
		if json.Unmarshal(data, &sess) == nil {
			sessions = append(sessions, sess)
		}
	}
	return sessions
}

// loadSession 从文件加载会话
func loadSession(id string) (*savedSession, error) {
	path := filepath.Join(sessionsDir(), id+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sess savedSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

// ==================== View ====================

func (m model) View() string {
	if m.quitting {
		var qb strings.Builder
		t := m.currentTheme
		brandStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent)).Bold(true)
		dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))
		borderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.BorderColor))
		qb.WriteString("\n")
		qb.WriteString(borderStyle.Render("  ╭──────────────────────────────────────╮") + "\n")
		qb.WriteString(borderStyle.Render("  │") + "  " + brandStyle.Render("ProxyClaw") + dimStyle.Render("  session saved. see you!  ") + borderStyle.Render("│") + "\n")
		qb.WriteString(borderStyle.Render("  ╰──────────────────────────────────────╯") + "\n")
		return qb.String()
	}

	var sb strings.Builder

	// ── 使用当前主题的颜色定义 ──
	t := m.currentTheme

	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))
	borderColor := lipgloss.Color(t.BorderColor)
	borderLineStyle := lipgloss.NewStyle().Foreground(borderColor)

	// ── 用户输入样式 ──
	userBorderStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.UserColor))
	userTextStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.UserColor))

	// ── AI 输出样式 ──
	aiStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.AIColor))

	// ── 工具调用样式 ──
	toolNameStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.ToolColor)).Bold(true)
	toolStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.ToolColor))

	// ── 工具结果样式 ──
	toolResultStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))

	// ── 信息样式 ──
	infoStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))
	infoPrefixStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))

	// ── 错误样式 ──
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.ErrorColor)).Bold(true)
	errPrefix := lipgloss.NewStyle().Foreground(lipgloss.Color(t.ErrorColor)).Bold(true).Render("✖ ")

	// ── 警告样式 ──
	warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.WarnColor))
	warnPrefix := lipgloss.NewStyle().Foreground(lipgloss.Color(t.WarnColor)).Bold(true).Render("⚡ ")

	// ── 输入区域样式 ──
	inputTextStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.InputFg)).
		Background(lipgloss.Color(t.InputBg))
	cursorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.InputBg)).
		Background(lipgloss.Color(t.InputFg)).
		Bold(true)
	promptStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.PromptColor)).
		Bold(true)

	// ── Header: 圆角边框品牌头 ──
	headerLeft := brandStyleHeader(t)
	headerRight := ""
	if m.running {
		frame := spinnerFrames[m.spinnerFrame%len(spinnerFrames)]
		headerRight = lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true).Render(frame + " working...")
	} else if m.paused {
		headerRight = lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor)).Render("● paused")
	}
	if m.sessionID != "" && headerRight == "" {
		headerRight = dimStyle.Render(m.sessionID[:12])
	} else if m.sessionID != "" && headerRight != "" {
		headerRight = dimStyle.Render(m.sessionID[:12]+" ") + headerRight
	}

	// 构建 header 内容
	headerContent := headerLeft
	if headerRight != "" {
		// 计算需要填充的空格数
		padLen := m.width - len("╭─ ") - visualLen(headerLeft) - visualLen(headerRight) - len(" ─╮")
		if padLen < 1 {
			padLen = 1
		}
		headerContent = headerLeft + strings.Repeat(" ", padLen) + headerRight
	}
	sb.WriteString(borderLineStyle.Render("╭─ ") + borderLineStyle.Render(headerContent) + borderLineStyle.Render(" ─╮") + "\n")

	// ── Messages (scrollable area) ──
	reservedBottom := 8 // header(2) + running_indicator(1) + input(2) + status(2) + help(1)
	if m.confirmReq != nil {
		reservedBottom += 5
	}
	if m.configStep != nil {
		reservedBottom += 1
	}
	if !m.running {
		reservedBottom -= 1 // 不运行时不需要 running indicator 的空间
	}
	availHeight := m.height - reservedBottom
	if availHeight < 3 {
		availHeight = 3
	}

	// 计算滚动位置
	startIdx := 0
	if m.scrollLocked && m.scrollOffset > 0 {
		startIdx = len(m.lines) - availHeight - m.scrollOffset
		if startIdx < 0 {
			startIdx = 0
		}
	} else if len(m.lines) > availHeight {
		startIdx = len(m.lines) - availHeight
	}

	endIdx := startIdx + availHeight
	if endIdx > len(m.lines) {
		endIdx = len(m.lines)
	}

	// ── Turn separator: 在每轮对话之间添加分割线 ──
	prevStyle := ""
	if startIdx > 0 {
		prevStyle = m.lines[startIdx-1].style
	}

	for idx, ln := range m.lines[startIdx:endIdx] {
		lineIdx := startIdx + idx

		// 在用户消息前添加回合分割线（第一轮不加）
		if ln.style == "user" && lineIdx > 0 && prevStyle != "user" {
			sepWidth := m.width - 4
			if sepWidth < 10 {
				sepWidth = 10
			}
			sb.WriteString(borderLineStyle.Render("  " + strings.Repeat("─", sepWidth)) + "\n")
		}
		if ln.style != "info" && ln.style != "warn" && ln.style != "error" {
			prevStyle = ln.style
		}

		// 折叠状态
		if ln.style == "tool" && m.isCollapsed(lineIdx) {
			sb.WriteString(borderLineStyle.Render("  │ ") + toolStyle.Render(truncateStr(ln.text, 50)+" ▸") + "\n")
			continue
		}

		switch ln.style {
		case "user":
			// 用户消息：动态宽度边框
			boxWidth := m.width - 4
			if boxWidth < 20 {
				boxWidth = 20
			}
			headerPad := boxWidth - 6
			if headerPad < 0 {
				headerPad = 0
			}
			sb.WriteString(userBorderStyle.Render("  ╭─ You " + strings.Repeat("─", headerPad) + "╮") + "\n")
			wrapped := wrapText(ln.text, boxWidth-4)
			for _, wline := range wrapped {
				sb.WriteString(userBorderStyle.Render("  │ ") + userTextStyle.Render(wline) + "\n")
			}
			sb.WriteString(userBorderStyle.Render("  ╰" + strings.Repeat("─", boxWidth) + "╯") + "\n")

		case "ai":
			// AI 消息：左侧缩进，无边框
			wrapped := wrapText(ln.text, m.width-4)
			for _, wline := range wrapped {
				sb.WriteString("  " + aiStyle.Render(wline) + "\n")
			}

		case "tool":
			// 工具调用：带边框的工具名
			toolLabel := truncateStr(ln.text, 60)
			borderLine := borderLineStyle.Render("  ├─ ⚙ ") + toolNameStyle.Render(toolLabel) + borderLineStyle.Render(" ─┤")
			sb.WriteString(borderLine + "\n")

		case "tool_result":
			sb.WriteString("     " + toolResultStyle.Render(ln.text) + "\n")

		case "error":
			sb.WriteString(errPrefix + errStyle.Render(ln.text) + "\n")

		case "warn":
			sb.WriteString(warnPrefix + warnStyle.Render(ln.text) + "\n")

		case "welcome":
			// 欢迎信息：品牌风格边框
			brandStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent)).Bold(true)
			dimStyle2 := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))
			welcomeBorder := lipgloss.NewStyle().Foreground(borderColor)
			boxW := m.width - 4
			if boxW < 30 {
				boxW = 30
			}
			sb.WriteString(welcomeBorder.Render("  ╭" + strings.Repeat("─", boxW) + "╮") + "\n")
			brandRendered := brandStyle.Render("⬢ ProxyClaw Agent") + " " + dimStyle2.Render("v2.0")
			brandPad := boxW - visualLen(brandRendered)
			if brandPad < 0 {
				brandPad = 0
			}
			sb.WriteString(welcomeBorder.Render("  │  " + brandRendered + strings.Repeat(" ", brandPad) + "│") + "\n")
			sb.WriteString(welcomeBorder.Render("  │" + strings.Repeat(" ", boxW) + "│") + "\n")
			hintText := "Type your task to get started, or use /help for commands."
			hintRendered := dimStyle2.Render(hintText)
			hintPad := boxW - visualLen(hintRendered) - 4
			if hintPad < 0 {
				hintPad = 0
			}
			sb.WriteString(welcomeBorder.Render("  │  " + hintRendered + strings.Repeat(" ", hintPad) + "  │") + "\n")
			sb.WriteString(welcomeBorder.Render("  ╰" + strings.Repeat("─", boxW) + "╯") + "\n")

		case "session":
			// Session 信息：解析参数并渲染
			sessionBorder := lipgloss.NewStyle().Foreground(borderColor)
			valueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.ToolColor)).Bold(true)
			boxW := m.width - 4
			if boxW < 30 {
				boxW = 30
			}

			if ln.text == "session_init" {
				// 新 session 初始化
				sb.WriteString(sessionBorder.Render("  ╭─ Session ─" + strings.Repeat("─", boxW-12) + "╮") + "\n")
				modeRendered := valueStyle.Render("direct")
				modeLine := "  │  Mode:     " + modeRendered
				modePad := boxW - visualLen(modeLine)
				if modePad < 0 {
					modePad = 0
				}
				sb.WriteString(sessionBorder.Render(modeLine + strings.Repeat(" ", modePad) + "│") + "\n")
				wsRendered := valueStyle.Render(truncateStr(m.config.workspace, boxW-18))
				wsLine := "  │  Workspace: " + wsRendered
				wsPad := boxW - visualLen(wsLine)
				if wsPad < 0 {
					wsPad = 0
				}
				sb.WriteString(sessionBorder.Render(wsLine + strings.Repeat(" ", wsPad) + "│") + "\n")
				if m.config.model != "" {
					modelRendered := valueStyle.Render(m.config.model)
					modelLine := "  │  Model:    " + modelRendered
					modelPad := boxW - visualLen(modelLine)
					if modelPad < 0 {
						modelPad = 0
					}
					sb.WriteString(sessionBorder.Render(modelLine + strings.Repeat(" ", modelPad) + "│") + "\n")
				}
				sb.WriteString(sessionBorder.Render("  ╰" + strings.Repeat("─", boxW) + "╯") + "\n")

			} else if strings.HasPrefix(ln.text, "session_resume:") {
				// 恢复 session
				parts := strings.Split(ln.text, ":")
				sessID := ""
				msgCount := "0"
				if len(parts) >= 3 {
					sessID = parts[1]
					msgCount = parts[2]
				}
				sb.WriteString(sessionBorder.Render("  ╭─ Session Resumed ─" + strings.Repeat("─", boxW-20) + "╮") + "\n")
				idRendered := valueStyle.Render(sessID)
				idLine := "  │  ID:       " + idRendered
				idPad := boxW - visualLen(idLine)
				if idPad < 0 {
					idPad = 0
				}
				sb.WriteString(sessionBorder.Render(idLine + strings.Repeat(" ", idPad) + "│") + "\n")
				countRendered := valueStyle.Render(msgCount)
				countLine := "  │  Messages: " + countRendered
				countPad := boxW - visualLen(countLine)
				if countPad < 0 {
					countPad = 0
				}
				sb.WriteString(sessionBorder.Render(countLine + strings.Repeat(" ", countPad) + "│") + "\n")
				hintRendered := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor)).Render("Type your next task to continue.")
				hintLine := "  │  " + hintRendered
				hintPad := boxW - visualLen(hintLine)
				if hintPad < 0 {
					hintPad = 0
				}
				sb.WriteString(sessionBorder.Render(hintLine + strings.Repeat(" ", hintPad) + "│") + "\n")
				sb.WriteString(sessionBorder.Render("  ╰" + strings.Repeat("─", boxW) + "╯") + "\n")
			} else {
				// 其他 session 消息，使用 info 样式
				sb.WriteString("  " + infoPrefixStyle.Render("ℹ ") + infoStyle.Render(ln.text) + "\n")
			}

		default:
			sb.WriteString("  " + infoPrefixStyle.Render("ℹ ") + infoStyle.Render(ln.text) + "\n")
		}
	}

	// Pad remaining space
	usedLines := endIdx - startIdx
	for i := 0; i < availHeight-usedLines; i++ {
		sb.WriteString("\n")
	}

	// ── 运行状态指示器（醒目动画） ──
	if m.running {
		frame := spinnerFrames[m.spinnerFrame%len(spinnerFrames)]
		runningStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true)
		runningBorder := lipgloss.NewStyle().Foreground(lipgloss.Color(t.BorderColor))
		indicator := runningBorder.Render("  ╭─ ") + runningStyle.Render(frame+" Agent is thinking...") + runningBorder.Render(" ─╮")
		sb.WriteString(indicator + "\n")
	}

	// ── Permission prompt ──
	if m.confirmReq != nil {
		permBorderStyle := lipgloss.NewStyle().Foreground(borderColor)
		permLabelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))
		permValueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.ToolColor)).Bold(true)
		permBtnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.AIColor)).Bold(true)

		sb.WriteString(permBorderStyle.Render("  ╭─ Permission Required ──────────────────────╮") + "\n")
		sb.WriteString(permBorderStyle.Render("  │ ") + permLabelStyle.Render("Tool: ") + permValueStyle.Render(m.confirmReq.toolName) + permBorderStyle.Render("  │") + "\n")
		preview := truncateStr(m.confirmReq.input, 38)
		sb.WriteString(permBorderStyle.Render("  │ ") + permLabelStyle.Render("Path: ") + permValueStyle.Render(preview) + permBorderStyle.Render("  │") + "\n")
		sb.WriteString(permBorderStyle.Render("  │") + "                                          " + permBorderStyle.Render("│") + "\n")
		sb.WriteString(permBorderStyle.Render("  │ ") + permBtnStyle.Render("[Y]es") + "   " + permBtnStyle.Render("[N]o") + "   " + permBtnStyle.Render("[A]lways") + permBorderStyle.Render("   │") + "\n")
		sb.WriteString(permBorderStyle.Render("  ╰─────────────────────────────────────────────╯") + "\n")

		// 确认输入行
		permInputWidth := m.width - 4
		if permInputWidth < 20 {
			permInputWidth = 20
		}
		permDottedTop := "  ╭" + strings.Repeat("· ", permInputWidth/2) + "╮"
		permDottedBot := "  ╰" + strings.Repeat("· ", permInputWidth/2) + "╯"
		sb.WriteString(borderLineStyle.Render(permDottedTop) + "\n")
		sb.WriteString(borderLineStyle.Render("  │ "))
		if m.confirmBuf == "" {
			sb.WriteString(cursorStyle.Render(" "))
		} else {
			before := m.confirmBuf[:m.cursor]
			after := m.confirmBuf[m.cursor:]
			cursorCh := " "
			if m.cursor < len(m.confirmBuf) {
				_, size := utf8.DecodeRuneInString(m.confirmBuf[m.cursor:])
				cursorCh = m.confirmBuf[m.cursor : m.cursor+size]
				after = m.confirmBuf[m.cursor+size:]
			}
			sb.WriteString(inputTextStyle.Render(before) + cursorStyle.Render(cursorCh) + inputTextStyle.Render(after))
		}
		sb.WriteString(borderLineStyle.Render("  │") + "\n")
		sb.WriteString(borderLineStyle.Render(permDottedBot) + "\n")

		return sb.String()
	}

	// ── Input area: 虚线边框（动态宽度） ──
	inputBorderWidth := m.width - 4 // 留出左右边距
	if inputBorderWidth < 20 {
		inputBorderWidth = 20
	}
	dottedTop := "  ╭" + strings.Repeat("· ", inputBorderWidth/2) + "╮"
	dottedBot := "  ╰" + strings.Repeat("· ", inputBorderWidth/2) + "╯"
	sb.WriteString(borderLineStyle.Render(dottedTop) + "\n")

	prompt := "> "
	if m.configStep != nil {
		prompt = "◇> "
	} else if m.agentMode == modePlan {
		prompt = "◇> "
	}
	promptStr := promptStyle.Render(prompt)

	// 多行输入
	inputLines := strings.Split(m.input, "\n")
	byteOff := 0
	cursorLine := -1
	cursorCol := 0
	for i, iline := range inputLines {
		lineLen := len(iline)
		if m.cursor >= byteOff && m.cursor <= byteOff+lineLen {
			cursorLine = i
			cursorCol = m.cursor - byteOff
			break
		}
		byteOff += lineLen + 1
	}

	for i, iline := range inputLines {
		prefix := "   "
		if i == 0 {
			prefix = promptStr
		}
		sb.WriteString(borderLineStyle.Render("  │ "))
		if i == cursorLine {
			before := iline[:cursorCol]
			after := iline[cursorCol:]
			cursorCh := " "
			if cursorCol < len(iline) {
				_, size := utf8.DecodeRuneInString(iline[cursorCol:])
				cursorCh = iline[cursorCol : cursorCol+size]
				after = iline[cursorCol+size:]
			}
			sb.WriteString(inputTextStyle.Render(prefix+before) + cursorStyle.Render(cursorCh) + inputTextStyle.Render(after))
		} else {
			sb.WriteString(inputTextStyle.Render(prefix + iline))
		}
		sb.WriteString(borderLineStyle.Render("  │") + "\n")
	}
	sb.WriteString(borderLineStyle.Render(dottedBot) + "\n")

	// ── Command completion popup ──
	if m.completion.active && len(m.completion.filtered) > 0 {
		popupBorder := lipgloss.NewStyle().Foreground(borderColor)
		selectedStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color(t.Accent)).
			Bold(true)
		normalStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.InfoColor))

		sb.WriteString(popupBorder.Render("  ╭─ Commands ─────────────────────────╮") + "\n")
		for i, cmd := range m.completion.filtered {
			indicator := "○"
			lineStyle := normalStyle
			if i == m.completion.selected {
				indicator = "●"
				lineStyle = selectedStyle
			}
			sb.WriteString(popupBorder.Render("  │ ") + lineStyle.Render(fmt.Sprintf("%s %s — %s", indicator, cmd.name, cmd.description)) + popupBorder.Render(" │") + "\n")
		}
		sb.WriteString(popupBorder.Render("  ╰────────────────────────────────────╯") + "\n")
	}

	// ── File reference popup ──
	if m.fileRef.active && len(m.fileRef.files) > 0 {
		popupBorder := lipgloss.NewStyle().Foreground(borderColor)
		selectedStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color(t.ToolColor)).
			Bold(true)
		normalStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.InfoColor))

		sb.WriteString(popupBorder.Render("  ╭─ Files ───────────────────────────╮") + "\n")
		for i, file := range m.fileRef.files {
			indicator := "○"
			lineStyle := normalStyle
			if i == m.fileRef.selected {
				indicator = "●"
				lineStyle = selectedStyle
			}
			sb.WriteString(popupBorder.Render("  │ ") + lineStyle.Render(fmt.Sprintf("%s %s", indicator, file)) + popupBorder.Render(" │") + "\n")
		}
		sb.WriteString(popupBorder.Render("  ╰────────────────────────────────────╯") + "\n")
	}

	// ── Session picker popup ──
	if m.sessionPicker.active && len(m.sessionPicker.sessions) > 0 {
		popupBorder := lipgloss.NewStyle().Foreground(borderColor)
		selectedStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color(t.Accent)).
			Bold(true)
		normalStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.InfoColor))
		dimPreview := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))

		sb.WriteString(popupBorder.Render("  ╭─ Sessions ─────────────────────────────────────────────╮") + "\n")
		for i, sess := range m.sessionPicker.sessions {
			indicator := "○"
			lineStyle := normalStyle
			if i == m.sessionPicker.selected {
				indicator = "●"
				lineStyle = selectedStyle
			}
			preview := ""
			if len(sess.Messages) > 0 {
				for _, msg := range sess.Messages {
					if msg.style == "user" {
						preview = truncateStr(msg.text, 35)
						break
					}
				}
			}
			timeStr := sess.CreatedAt.Format("01-02 15:04")
			line := fmt.Sprintf("%s %s  model=%s  msgs=%d  %s",
				indicator, sess.ID[:12], sess.Model, len(sess.Messages), timeStr)
			sb.WriteString(popupBorder.Render("  │ ") + lineStyle.Render(line) + popupBorder.Render(" │") + "\n")
			if preview != "" {
				sb.WriteString(popupBorder.Render("  │   ") + dimPreview.Render(preview) + popupBorder.Render("              │") + "\n")
			}
		}
		sb.WriteString(popupBorder.Render("  ╰────────────────────────────────────────────────────────╯") + "\n")
	}

	// ── Theme picker popup ──
	if m.themePicker.active && len(m.themePicker.themes) > 0 {
		popupBorder := lipgloss.NewStyle().Foreground(borderColor)
		selectedStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color(t.Accent)).
			Bold(true)
		normalStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.InfoColor))

		sb.WriteString(popupBorder.Render("  ╭─ Themes ───────────────────────────────────────────────╮") + "\n")
		for i, th := range m.themePicker.themes {
			indicator := "○"
			lineStyle := normalStyle
			if i == m.themePicker.selected {
				indicator = "●"
				lineStyle = selectedStyle
			}
			preview := lipgloss.NewStyle().Foreground(lipgloss.Color(th.UserColor)).Render("■") + " " +
				lipgloss.NewStyle().Foreground(lipgloss.Color(th.AIColor)).Render("■") + " " +
				lipgloss.NewStyle().Foreground(lipgloss.Color(th.ToolColor)).Render("■")
			line := fmt.Sprintf("%s %s  %s", indicator, th.Name, preview)
			sb.WriteString(popupBorder.Render("  │ ") + lineStyle.Render(line) + popupBorder.Render(" │") + "\n")
		}
		sb.WriteString(popupBorder.Render("  ╰────────────────────────────────────────────────────────╯") + "\n")
	}

	// ── Status bar: 圆角边框 ──
	sb.WriteString(borderLineStyle.Render("╭──────────────────────────────────────────────────────────────────────────────────────╮") + "\n")

	modeColor := lipgloss.Color("34")
	if m.agentMode == modePlan {
		modeColor = lipgloss.Color("214")
	}
	modeTagStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Background(modeColor).
		Padding(0, 1).
		Bold(true)

	statusItems := []string{}
	statusItems = append(statusItems, modeTagStyle.Render(fmt.Sprintf(" %s ", strings.ToUpper(string(m.agentMode)))))

	if m.lastRoute.backend != "" {
		shortBackend := m.lastRoute.backend
		if strings.Contains(shortBackend, " ") {
			shortBackend = shortBackend[:strings.Index(shortBackend, " ")]
		}
		statusItems = append(statusItems, dimStyle.Render(shortBackend))
	}

	if m.config.model != "" {
		statusItems = append(statusItems, lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent)).Bold(true).Render(m.config.model))
	}

	dir := m.config.workspace
	if parts := strings.Split(dir, "/"); len(parts) > 2 {
		dir = "~/" + parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
	statusItems = append(statusItems, dimStyle.Render(dir))

	if m.sessionID != "" {
		statusItems = append(statusItems, dimStyle.Render(m.sessionID[:8]))
	}

	if m.running {
		statusItems = append(statusItems, lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true).Render("● running"))
	} else if m.paused {
		statusItems = append(statusItems, lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor)).Render("● paused"))
	}

	// 滚动位置指示器
	if m.scrollLocked && m.scrollOffset > 0 {
		totalLines := len(m.lines)
		scrollPercent := 0
		if totalLines > 0 {
			scrollPercent = (m.scrollOffset * 100) / totalLines
			if scrollPercent > 100 {
				scrollPercent = 100
			}
		}
		scrollIndicator := fmt.Sprintf("↕ %d%%↑", scrollPercent)
		statusItems = append(statusItems, lipgloss.NewStyle().Foreground(lipgloss.Color(t.WarnColor)).Bold(true).Render(scrollIndicator))
	}

	sep := borderLineStyle.Render(" │ ")
	sb.WriteString(borderLineStyle.Render("│ ") + strings.Join(statusItems, sep) + borderLineStyle.Render(" │") + "\n")
	sb.WriteString(borderLineStyle.Render("╰──────────────────────────────────────────────────────────────────────────────────────╯") + "\n")

	// ── Help text ──
	sb.WriteString(dimStyle.Render("  Tab mode │ / help │ @ files │ PgUp/PgDn scroll │ Esc quit"))

	return sb.String()
}

// brandStyleHeader 返回品牌头部左侧内容
func brandStyleHeader(t theme) string {
	var b strings.Builder
	brandStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent)).Bold(true)
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.InfoColor))
	b.WriteString(brandStyle.Render("ProxyClaw"))
	b.WriteString(dimStyle.Render(" v2.0"))
	return b.String()
}

// visualLen 返回字符串的视觉宽度（跳过 ANSI 转义序列）
func visualLen(s string) int {
	// 简单实现：去除 ANSI 转义序列后计算长度
	clean := s
	for {
		start := strings.Index(clean, "\x1b[")
		if start == -1 {
			break
		}
		end := strings.Index(clean[start:], "m")
		if end == -1 {
			break
		}
		clean = clean[:start] + clean[start+end+1:]
	}
	return len(clean)
}

// wrapText 将文本按宽度折行
func wrapText(text string, maxWidth int) []string {
	if maxWidth <= 0 {
		maxWidth = 60
	}
	if len(text) <= maxWidth {
		return []string{text}
	}
	var lines []string
	for len(text) > maxWidth {
		// 尝试在空格处断行
		breakAt := maxWidth
		for i := maxWidth; i > maxWidth/2; i-- {
			if i < len(text) && text[i] == ' ' {
				breakAt = i
				break
			}
		}
		lines = append(lines, text[:breakAt])
		text = strings.TrimLeft(text[breakAt:], " ")
	}
	if text != "" {
		lines = append(lines, text)
	}
	return lines
}

// ==================== Spinner ====================

var spinnerFrames = []string{"·", "✢", "✳", "✶", "✻", "✽"}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Millisecond*100, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// ==================== Types ====================

type startSessionMsg struct{}
type sendPromptMsg string
type confirmResultMsg string
type tickMsg time.Time
type scrollMsg struct{} // 新消息到达时触发滚动

type agentEventMsg struct {
	evt agentcore.AgentEvent
}

type permissionRequestMsg struct {
	confirmID string
	toolName  string
	input     string
}

type agentErrorMsg struct {
	err error
}

// sseEventMsg server mode SSE event (backward compat)
type sseEventMsg struct {
	evt AgentEvent
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}


