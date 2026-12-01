package cli

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/xiws/ant/internal/model"
	"github.com/xiws/ant/internal/session"
)

// options 是解析后的命令行。
type options struct {
	command string // "" | new | sessions | show | export | init | models | config | version | help
	prompt  string
	rest    []string // show/export 的 id、help 的子命令

	model          string
	mode           model.Mode
	sessionID      string
	newSession     bool
	nodeModels     map[string]string
	yes            bool
	nonInteractive bool
	jsonOut        bool
	logLevel       string
	noColor        bool
	help           bool
	showVersion    bool
	force          bool
	showEvents     bool
	verbose        bool
	verboseSet     bool
	output         string
	format         string

	limit        int
	filterMode   model.Mode
	filterStatus session.Status

	listen string // --listen，默认 127.0.0.1:7788
	open   bool   // --open
}

var commandNames = map[string]bool{
	"new": true, "sessions": true, "show": true, "export": true, "init": true,
	"models": true, "config": true, "version": true, "help": true,
	"serve": true,
}

// parseArgs 解析 `ant [flags] [prompt...]` 与子命令。
// 首个参数精确匹配子命令名时按子命令处理（§3.1）。
func parseArgs(args []string) (options, error) {
	opts := options{limit: 20, nodeModels: map[string]string{}, listen: "127.0.0.1:7788"}
	i := 0
	if len(args) > 0 && commandNames[args[0]] {
		opts.command = args[0]
		i = 1
	}

	var promptParts []string
	for i < len(args) {
		arg := args[i]
		if arg == "--" {
			promptParts = append(promptParts, args[i+1:]...)
			break
		}
		if arg == "" || arg[0] != '-' || arg == "-" {
			if opts.command == "show" || opts.command == "help" || opts.command == "export" {
				opts.rest = append(opts.rest, arg)
			} else {
				promptParts = append(promptParts, arg)
			}
			i++
			continue
		}

		name, inlineValue, hasInline := splitFlag(arg)
		value := func() (string, error) {
			if hasInline {
				return inlineValue, nil
			}
			if i+1 >= len(args) {
				return "", usageErrorf("参数 %s 缺少取值", name)
			}
			i++
			return args[i], nil
		}

		switch name {
		case "-p", "--model":
			v, err := value()
			if err != nil {
				return opts, err
			}
			opts.model = v
		case "-m", "--mode":
			v, err := value()
			if err != nil {
				return opts, err
			}
			mode := model.Mode(v)
			if !mode.Valid() {
				return opts, usageErrorf("未知模式 %q（可选 code|plan|ask|council）", v)
			}
			opts.mode = mode
		case "-s", "--session":
			v, err := value()
			if err != nil {
				return opts, err
			}
			opts.sessionID = v
		case "--new":
			opts.newSession = true
		case "--node-model":
			v, err := value()
			if err != nil {
				return opts, err
			}
			parts := strings.SplitN(v, "=", 2)
			if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
				return opts, usageErrorf("--node-model 需要 <node>=<alias>，实际 %q", v)
			}
			opts.nodeModels[parts[0]] = parts[1]
		case "-y", "--yes":
			opts.yes = true
		case "--non-interactive":
			opts.nonInteractive = true
		case "--json":
			opts.jsonOut = true
		case "--log-level":
			v, err := value()
			if err != nil {
				return opts, err
			}
			switch v {
			case "error", "warn", "info", "debug":
				opts.logLevel = v
			default:
				return opts, usageErrorf("--log-level 取值必须是 error|warn|info|debug")
			}
		case "--no-color":
			opts.noColor = true
		case "-h", "--help":
			opts.help = true
		case "--version":
			opts.showVersion = true
		case "--force":
			opts.force = true
		case "--events":
			opts.showEvents = true
		case "--listen":
			v, err := value()
			if err != nil {
				return opts, err
			}
			opts.listen = v
		case "--open":
			opts.open = true
		case "-v", "--verbose":
			opts.verbose = true
			opts.verboseSet = true
		case "--no-verbose":
			opts.verbose = false
			opts.verboseSet = true
		case "-o", "--output":
			v, err := value()
			if err != nil {
				return opts, err
			}
			opts.output = v
		case "--format":
			v, err := value()
			if err != nil {
				return opts, err
			}
			opts.format = strings.ToLower(strings.TrimSpace(v))
		case "--limit":
			v, err := value()
			if err != nil {
				return opts, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return opts, usageErrorf("--limit 需要非负整数")
			}
			opts.limit = n
		case "--status":
			v, err := value()
			if err != nil {
				return opts, err
			}
			opts.filterStatus = session.Status(v)
		default:
			return opts, usageErrorf("未知参数 %s", arg)
		}
		i++
	}

	opts.prompt = strings.TrimSpace(strings.Join(promptParts, " "))
	if opts.command == "" && promptParts != nil {
		opts.prompt = strings.TrimSpace(strings.Join(promptParts, " "))
	}
	if opts.command == "sessions" {
		opts.filterMode = opts.mode
	}
	if opts.help && opts.command == "" {
		opts.command = "help"
	}
	if opts.showVersion {
		opts.command = "version"
	}
	if len(opts.rest) > 1 {
		opts.rest = opts.rest[:1]
	}
	if opts.command != "export" && (opts.output != "" || opts.format != "") {
		return opts, usageErrorf("-o/--output 与 --format 只能用于 ant export")
	}
	if err := validateServeOptions(opts); err != nil {
		return opts, err
	}
	return opts, nil
}

// validateServeOptions 把 serve 与普通对话参数隔离开（§22.9.5）。
func validateServeOptions(opts options) error {
	if opts.command != "serve" {
		return nil
	}
	if opts.prompt != "" || len(opts.rest) > 0 {
		return usageErrorf("ant serve 不接受任务文本；请直接运行 ant \"prompt\"")
	}
	if opts.jsonOut {
		return usageErrorf("ant serve 不支持 --json（服务日志走 stderr）")
	}
	if opts.sessionID != "" || opts.newSession {
		return usageErrorf("ant serve 不接受 -s/--session 或 --new；它不打开也不创建 session")
	}
	if opts.model != "" || opts.mode != "" {
		return usageErrorf("ant serve 不接受 -p/--model 或 -m/--mode；请用 ant \"prompt\" 设置")
	}
	if opts.yes || opts.nonInteractive {
		return usageErrorf("ant serve 不涉及审批/提问；-y/--non-interactive 无意义")
	}
	if err := validateListenAddr(opts.listen); err != nil {
		return err
	}
	return nil
}

// validateListenAddr 校验 --listen 是 host:port 且 host 只允许回环地址。
func validateListenAddr(addr string) error {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return usageErrorf("--listen 需要 host:port（如 127.0.0.1:7788）：%v", err)
	}
	if host == "" {
		return usageErrorf("--listen 必须显式指定 host（127.0.0.1、localhost、::1 或 0.0.0.0）")
	}
	if !isLoopbackHost(host) && host != "0.0.0.0" && host != "::" {
		return usageErrorf("--listen 只允许回环地址（127.0.0.1/localhost/[::1]）或 0.0.0.0/::，实际 %q", host)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return usageErrorf("--listen 端口必须是 0-65535 的整数")
	}
	return nil
}

// isLoopbackHost 报告 host 是否为 localhost 或回环 IP。
func isLoopbackHost(host string) bool {
	trimmed := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	trimmed = strings.Trim(trimmed, "[]")
	if trimmed == "localhost" {
		return true
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func splitFlag(arg string) (name, value string, hasValue bool) {
	if i := strings.IndexByte(arg, '='); i > 0 {
		return arg[:i], arg[i+1:], true
	}
	return arg, "", false
}

// usageError 表示参数/用法错误（退出码 2）。
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usageErrorf(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

func isUsageError(err error) bool {
	_, ok := err.(*usageError)
	return ok
}

const usageText = `ant - AI coding agent

Usage:
  ant [flags] [prompt...]
  ant new [flags] [prompt...]
  ant sessions [flags]
  ant show <session-id>
  ant export [session-id] [--format html|md] [-o path|-] [--events]
  ant init [--force]
  ant models
  ant config
  ant serve [--listen host:port] [--open]
  ant version
  ant help

Modes:
  code     修改代码并由 verifier 验证（默认）
  plan     规划 -> 三方评审 -> 聚合 -> 验证，输出 plan.md
  ask      只读问答
  council  修改 -> 三方评审 -> 聚合 -> 验证

Flags:
  -p, --model string       模型别名（models[].name）
  -m, --mode string        模式：code|plan|ask|council
  -s, --session string     指定 session（支持短前缀）
      --new                强制新建 session
      --node-model strings 节点级模型覆盖，如 code=deepseek-v4-flash
  -y, --yes                自动批准非硬拒绝操作（危险）
      --non-interactive    禁止交互；需要审批/提问时退出码 4
      --json               stdout 输出 NDJSON 事件
      --log-level string   error|warn|info|debug
  -v, --verbose            实时展示节点/请求/响应/工具结果详情
      --no-verbose         关闭详细输出（覆盖 settings.ui.verbose）
  -o, --output string      export 输出路径；- 表示 stdout
      --format string      export 格式：html|md
      --no-color           关闭颜色
  -h, --help               帮助
      --version            版本

Serve Flags:
      --listen string      监听地址；回环地址或 0.0.0.0/::（默认 127.0.0.1:7788）
      --open               启动后尝试用系统浏览器打开

Exit codes:
  0 成功  1 任务失败  2 用法/配置错误  3 中断  4 需要审批/提问  5 Provider 失败
`

const commandHelp = `ant show <session-id> [--events]   查看 session 摘要/事件
ant export [session-id] [--format html|md] [-o path|-] [--events]
                                   导出完整链路（prompt/请求/响应/工具结果）
ant sessions [--limit N] [--mode M] [--status S] [--json]
ant init [--force]               创建空白 .ant/project.md（--force 重新生成骨架）
ant models                       列出模型别名与能力
ant config                       打印合并后的配置（密钥打码）
ant serve [--listen addr] [--open] 启动本地只读 Web（默认 127.0.0.1:7788）
ant version                      版本信息`
