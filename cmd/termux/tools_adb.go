package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// adbTools returns the ADB-backed UI-automation tools. They drive the device
// GUI through Android Debug Bridge: screenshot, tap, swipe, text input, and
// view-hierarchy inspection. They require an authorised adb connection (see
// adb_connect / adb_pair) and grant broad control of the device, so the host
// MUST gate them behind user approval.
func adbTools() []ToolSpec {
	return []ToolSpec{
		adbDevicesTool(),
		adbConnectTool(),
		adbPairTool(),
		uiScreenSizeTool(),
		uiCurrentAppTool(),
		uiScreenshotTool(),
		uiDumpTool(),
		uiFindTool(),
		uiFindAndTapTool(),
		uiTapTool(),
		uiSwipeTool(),
		uiLongPressTool(),
		uiTextTool(),
		uiPasteTextTool(),
		uiKeyeventTool(),
	}
}

// serialOpt and timeoutOpt are shared parameters used by most ADB tools.
func serialOpt() mcp.ToolOption {
	return mcp.WithString("serial", mcp.Description("Target device serial (adb -s). Defaults to the only connected device or $DROIDMCP_ADB_SERIAL."))
}

func timeoutOpt() mcp.ToolOption {
	return mcp.WithNumber("timeout_seconds", mcp.Description("Per-call timeout"))
}

func adbDevicesTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("adb_devices",
			mcp.WithDescription("List adb devices/emulators currently attached (adb devices -l)."),
			mcp.WithReadOnlyHintAnnotation(true),
			timeoutOpt(),
		),
		Handler: handleAdbDevices,
	}
}

func adbConnectTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("adb_connect",
			mcp.WithDescription("Connect to an adb endpoint over TCP, e.g. on-device wireless debugging (adb connect host:port)."),
			mcp.WithString("host", mcp.Description("Host/IP (default 127.0.0.1 for on-device wireless debugging)")),
			mcp.WithNumber("port", mcp.Required(), mcp.Description("Port from Developer options > Wireless debugging")),
			timeoutOpt(),
		),
		Handler: handleAdbConnect,
	}
}

func adbPairTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("adb_pair",
			mcp.WithDescription("Pair for wireless debugging (adb pair host:port code). Use the pairing port + 6-digit code from Developer options."),
			mcp.WithString("host", mcp.Description("Host/IP (default 127.0.0.1)")),
			mcp.WithNumber("port", mcp.Required(), mcp.Description("Pairing port ('Pair device with pairing code')")),
			mcp.WithString("code", mcp.Required(), mcp.Description("6-digit pairing code")),
			timeoutOpt(),
		),
		Handler: handleAdbPair,
	}
}

func uiScreenSizeTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_screen_size",
			mcp.WithDescription("Get the device screen resolution (adb shell wm size)."),
			mcp.WithReadOnlyHintAnnotation(true),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIScreenSize,
	}
}

func uiCurrentAppTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_current_app",
			mcp.WithDescription("Report the foreground app component (package/activity)."),
			mcp.WithReadOnlyHintAnnotation(true),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUICurrentApp,
	}
}

func uiScreenshotTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_screenshot",
			mcp.WithDescription("Capture a PNG screenshot to a local file (adb exec-out screencap -p)."),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("output_path", mcp.Description("Local PNG path (default $HOME/droidmcp_screenshot.png)")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIScreenshot,
	}
}

func uiDumpTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_dump",
			mcp.WithDescription("Dump the on-screen view hierarchy as a flat element list (text, resource-id, bounds, tap center). Use this to discover what is on screen."),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithBoolean("clickable_only", mcp.Description("Only return clickable elements (default false)")),
			mcp.WithNumber("max", mcp.Description("Max elements to return (default 200)")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIDump,
	}
}

func uiFindTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_find",
			mcp.WithDescription("Find on-screen elements matching text/content-desc/resource-id, with their tap centers."),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("text", mcp.Required(), mcp.Description("Query string")),
			mcp.WithBoolean("partial", mcp.Description("Substring match (default true); false = exact text match")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIFind,
	}
}

func uiFindAndTapTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_find_and_tap",
			mcp.WithDescription("Find an element by text and tap its center (prefers a clickable match). DESTRUCTIVE: interacts with the live UI."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(true),
			mcp.WithString("text", mcp.Required(), mcp.Description("Text/content-desc/resource-id to find")),
			mcp.WithBoolean("partial", mcp.Description("Substring match (default true)")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIFindAndTap,
	}
}

func uiTapTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_tap",
			mcp.WithDescription("Tap screen coordinates (adb shell input tap x y). DESTRUCTIVE."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithNumber("x", mcp.Required(), mcp.Description("X pixel")),
			mcp.WithNumber("y", mcp.Required(), mcp.Description("Y pixel")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUITap,
	}
}

func uiSwipeTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_swipe",
			mcp.WithDescription("Swipe from (x1,y1) to (x2,y2) over duration_ms (adb shell input swipe). DESTRUCTIVE."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithNumber("x1", mcp.Required()),
			mcp.WithNumber("y1", mcp.Required()),
			mcp.WithNumber("x2", mcp.Required()),
			mcp.WithNumber("y2", mcp.Required()),
			mcp.WithNumber("duration_ms", mcp.Description("Swipe duration in ms (default 300)")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUISwipe,
	}
}

func uiLongPressTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_long_press",
			mcp.WithDescription("Long-press a coordinate (zero-distance swipe held for duration_ms). DESTRUCTIVE."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithNumber("x", mcp.Required()),
			mcp.WithNumber("y", mcp.Required()),
			mcp.WithNumber("duration_ms", mcp.Description("Press duration in ms (default 1000)")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUILongPress,
	}
}

func uiTextTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_text",
			mcp.WithDescription("Type ASCII text into the focused field (adb shell input text). For non-ASCII/complex text use ui_paste_text. DESTRUCTIVE."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("text", mcp.Required(), mcp.Description("ASCII text to type")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIText,
	}
}

func uiPasteTextTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_paste_text",
			mcp.WithDescription("Set the device clipboard (termux-clipboard-set) then paste it into the focused field (KEYCODE_PASTE). Handles Unicode. DESTRUCTIVE."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("text", mcp.Required(), mcp.Description("Text to paste (any Unicode)")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIPasteText,
	}
}

func uiKeyeventTool() ToolSpec {
	return ToolSpec{
		Tool: mcp.NewTool("ui_keyevent",
			mcp.WithDescription("Send a key event. Accepts a numeric keycode, a KEYCODE_* name, or an alias (home, back, recents, enter, menu, search, volume_up, volume_down, dpad_*). DESTRUCTIVE."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("keycode", mcp.Required(), mcp.Description("Keycode number, KEYCODE_* name, or alias")),
			serialOpt(), timeoutOpt(),
		),
		Handler: handleUIKeyevent,
	}
}

// --- handlers ---

func adbSerialArg(req mcp.CallToolRequest) string { return req.GetString("serial", "") }

func handleAdbDevices(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return runAdb(ctx, "", timeoutFromReq(req), "devices", "-l")
}

func handleAdbConnect(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	port, err := req.RequireInt("port")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	host := req.GetString("host", "127.0.0.1")
	return runAdb(ctx, "", timeoutFromReq(req), "connect", host+":"+strconv.Itoa(port))
}

func handleAdbPair(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	port, err := req.RequireInt("port")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	code, err := req.RequireString("code")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	host := req.GetString("host", "127.0.0.1")
	return runAdb(ctx, "", timeoutFromReq(req), "pair", host+":"+strconv.Itoa(port), code)
}

func handleUIScreenSize(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return runAdbShell(ctx, adbSerialArg(req), timeoutFromReq(req), "wm", "size")
}

func handleUICurrentApp(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	res, err := runCommand(ctx, execOptions{
		Command: "adb",
		Args:    adbShellArgs(adbSerialArg(req), "dumpsys activity activities | grep ResumedActivity"),
		Timeout: timeoutFromReq(req),
		Trusted: true,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	out := struct {
		Package   string `json:"package,omitempty"`
		Activity  string `json:"activity,omitempty"`
		Component string `json:"component,omitempty"`
		Raw       string `json:"raw,omitempty"`
	}{Raw: strings.TrimSpace(res.Stdout)}
	if m := componentRe.FindStringSubmatch(res.Stdout); m != nil {
		out.Package, out.Activity, out.Component = m[1], m[2], m[0]
	}
	return jsonResult(out)
}

func handleUIScreenshot(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	out := req.GetString("output_path", "")
	if out == "" {
		out = filepath.Join(os.Getenv("HOME"), "droidmcp_screenshot.png")
	}
	data, err := adbExecOut(ctx, adbSerialArg(req), timeoutFromReq(req), "screencap", "-p")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(struct {
		Path  string `json:"path"`
		Bytes int    `json:"bytes"`
	}{Path: out, Bytes: len(data)})
}

func handleUIDump(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	data, err := dumpUIXML(ctx, adbSerialArg(req), timeoutFromReq(req))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	els, err := parseUIHierarchy(data)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if req.GetBool("clickable_only", false) {
		var filtered []uiElement
		for _, e := range els {
			if e.Clickable {
				filtered = append(filtered, e)
			}
		}
		els = filtered
	}
	total := len(els)
	truncated := false
	if max := req.GetInt("max", 200); max > 0 && len(els) > max {
		els = els[:max]
		truncated = true
	}
	return jsonResult(struct {
		Count     int         `json:"count"`
		Total     int         `json:"total"`
		Truncated bool        `json:"truncated,omitempty"`
		Elements  []uiElement `json:"elements"`
	}{Count: len(els), Total: total, Truncated: truncated, Elements: els})
}

func handleUIFind(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	text, err := req.RequireString("text")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	data, err := dumpUIXML(ctx, adbSerialArg(req), timeoutFromReq(req))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	els, err := parseUIHierarchy(data)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	matches := matchElements(els, text, req.GetBool("partial", true))
	return jsonResult(struct {
		Query   string      `json:"query"`
		Count   int         `json:"count"`
		Matches []uiElement `json:"matches"`
	}{Query: text, Count: len(matches), Matches: matches})
}

func handleUIFindAndTap(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	text, err := req.RequireString("text")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	serial := adbSerialArg(req)
	timeout := timeoutFromReq(req)
	data, err := dumpUIXML(ctx, serial, timeout)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	els, err := parseUIHierarchy(data)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	matches := matchElements(els, text, req.GetBool("partial", true))
	target, ok := bestTapTarget(matches)
	if !ok {
		return mcp.NewToolResultError(fmt.Sprintf("no tappable element found for %q (matches=%d)", text, len(matches))), nil
	}
	res, err := runCommand(ctx, execOptions{
		Command: "adb",
		Args:    adbShellArgs(serial, "input", "tap", strconv.Itoa(target.CenterX), strconv.Itoa(target.CenterY)),
		Timeout: timeout,
		Trusted: true,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if res.ExitCode != 0 {
		return mcp.NewToolResultError(fmt.Sprintf("tap failed (exit %d): %s", res.ExitCode, strings.TrimSpace(res.Stderr))), nil
	}
	return jsonResult(struct {
		Tapped  uiElement `json:"tapped"`
		X       int       `json:"x"`
		Y       int       `json:"y"`
		Matches int       `json:"matches"`
	}{Tapped: target, X: target.CenterX, Y: target.CenterY, Matches: len(matches)})
}

func handleUITap(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	x, err := req.RequireInt("x")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	y, err := req.RequireInt("y")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return runAdbShell(ctx, adbSerialArg(req), timeoutFromReq(req), "input", "tap", strconv.Itoa(x), strconv.Itoa(y))
}

func handleUISwipe(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	x1, err := req.RequireInt("x1")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	y1, err := req.RequireInt("y1")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	x2, err := req.RequireInt("x2")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	y2, err := req.RequireInt("y2")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	dur := req.GetInt("duration_ms", 300)
	return runAdbShell(ctx, adbSerialArg(req), timeoutFromReq(req),
		"input", "swipe", strconv.Itoa(x1), strconv.Itoa(y1), strconv.Itoa(x2), strconv.Itoa(y2), strconv.Itoa(dur))
}

func handleUILongPress(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	x, err := req.RequireInt("x")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	y, err := req.RequireInt("y")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	dur := req.GetInt("duration_ms", 1000)
	xs, ys := strconv.Itoa(x), strconv.Itoa(y)
	return runAdbShell(ctx, adbSerialArg(req), timeoutFromReq(req),
		"input", "swipe", xs, ys, xs, ys, strconv.Itoa(dur))
}

func handleUIText(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	text, err := req.RequireString("text")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return runAdbShell(ctx, adbSerialArg(req), timeoutFromReq(req), "input", "text", escapeInputText(text))
}

func handleUIPasteText(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	text, err := req.RequireString("text")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	serial := adbSerialArg(req)
	timeout := timeoutFromReq(req)
	if _, err := runCommand(ctx, execOptions{
		Command: "termux-clipboard-set",
		Stdin:   text,
		Timeout: timeout,
		Trusted: true,
	}); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("clipboard-set: %v", err)), nil
	}
	res, err := runCommand(ctx, execOptions{
		Command: "adb",
		Args:    adbShellArgs(serial, "input", "keyevent", "279"),
		Timeout: timeout,
		Trusted: true,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if res.ExitCode != 0 {
		return mcp.NewToolResultError(fmt.Sprintf("paste failed (exit %d): %s", res.ExitCode, strings.TrimSpace(res.Stderr))), nil
	}
	return jsonResult(struct {
		Pasted string `json:"pasted"`
		Method string `json:"method"`
	}{Pasted: text, Method: "clipboard+KEYCODE_PASTE"})
}

func handleUIKeyevent(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	kc, err := req.RequireString("keycode")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return runAdbShell(ctx, adbSerialArg(req), timeoutFromReq(req), "input", "keyevent", resolveKeycode(kc))
}
