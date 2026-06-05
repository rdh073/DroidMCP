package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

// adbSerialEnv lets the operator pin a default device serial so every ui_*
// tool targets the same device without passing `serial` on each call.
const adbSerialEnv = "DROIDMCP_ADB_SERIAL"

// adbArgs builds an adb argument list, inserting `-s <serial>` when a serial is
// given. A per-call serial wins over the DROIDMCP_ADB_SERIAL default.
func adbArgs(serial string, rest ...string) []string {
	if serial == "" {
		serial = os.Getenv(adbSerialEnv)
	}
	out := make([]string, 0, len(rest)+2)
	if serial != "" {
		out = append(out, "-s", serial)
	}
	return append(out, rest...)
}

// adbShellArgs builds `[-s serial] shell <rest...>`.
func adbShellArgs(serial string, rest ...string) []string {
	return adbArgs(serial, append([]string{"shell"}, rest...)...)
}

// runAdb runs an adb subcommand through the shared execution path and renders
// the standard JSON result. ADB tools are Trusted: the operator opted into
// device control by deploying mcp-termux; the allowlist guards only the
// generic shell.
func runAdb(ctx context.Context, serial string, timeout time.Duration, rest ...string) (*mcp.CallToolResult, error) {
	return runAndRender(ctx, execOptions{
		Command: "adb",
		Args:    adbArgs(serial, rest...),
		Timeout: timeout,
		Trusted: true,
	})
}

// runAdbShell runs `adb [-s serial] shell <rest...>`.
func runAdbShell(ctx context.Context, serial string, timeout time.Duration, rest ...string) (*mcp.CallToolResult, error) {
	return runAdb(ctx, serial, timeout, append([]string{"shell"}, rest...)...)
}

// adbExecOut runs `adb [-s serial] exec-out <rest...>` and returns raw stdout
// bytes (no UTF-8 sanitising) so binary payloads like PNG screenshots survive.
func adbExecOut(ctx context.Context, serial string, timeout time.Duration, rest ...string) ([]byte, error) {
	if timeout <= 0 {
		timeout = defaultExecTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "adb", adbArgs(serial, append([]string{"exec-out"}, rest...)...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%v: %s", err, msg)
		}
		return nil, err
	}
	return out, nil
}

// --- UI hierarchy (uiautomator dump) parsing ---

type uiNode struct {
	Text        string   `xml:"text,attr"`
	ResourceID  string   `xml:"resource-id,attr"`
	Class       string   `xml:"class,attr"`
	Package     string   `xml:"package,attr"`
	ContentDesc string   `xml:"content-desc,attr"`
	Clickable   string   `xml:"clickable,attr"`
	Bounds      string   `xml:"bounds,attr"`
	Nodes       []uiNode `xml:"node"`
}

type uiHierarchy struct {
	XMLName xml.Name `xml:"hierarchy"`
	Nodes   []uiNode `xml:"node"`
}

// uiElement is the flattened, LLM-friendly view of a node: identifying text
// plus the tap target (center of its bounds).
type uiElement struct {
	Text        string `json:"text,omitempty"`
	ResourceID  string `json:"resource_id,omitempty"`
	Class       string `json:"class,omitempty"`
	ContentDesc string `json:"content_desc,omitempty"`
	Clickable   bool   `json:"clickable"`
	Bounds      string `json:"bounds,omitempty"`
	CenterX     int    `json:"center_x"`
	CenterY     int    `json:"center_y"`
}

var boundsRe = regexp.MustCompile(`\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]`)

// parseBounds extracts the rectangle from a uiautomator bounds string of the
// form "[x1,y1][x2,y2]".
func parseBounds(s string) (x1, y1, x2, y2 int, ok bool) {
	m := boundsRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, 0, 0, false
	}
	x1, _ = strconv.Atoi(m[1])
	y1, _ = strconv.Atoi(m[2])
	x2, _ = strconv.Atoi(m[3])
	y2, _ = strconv.Atoi(m[4])
	return x1, y1, x2, y2, true
}

// boundsCenter returns the midpoint of a bounds string.
func boundsCenter(s string) (int, int, bool) {
	x1, y1, x2, y2, ok := parseBounds(s)
	if !ok {
		return 0, 0, false
	}
	return (x1 + x2) / 2, (y1 + y2) / 2, true
}

func flattenNode(n uiNode, out *[]uiElement) {
	el := uiElement{
		Text:        n.Text,
		ResourceID:  n.ResourceID,
		Class:       n.Class,
		ContentDesc: n.ContentDesc,
		Clickable:   n.Clickable == "true",
		Bounds:      n.Bounds,
	}
	if cx, cy, ok := boundsCenter(n.Bounds); ok {
		el.CenterX, el.CenterY = cx, cy
	}
	*out = append(*out, el)
	for _, c := range n.Nodes {
		flattenNode(c, out)
	}
}

// parseUIHierarchy flattens a uiautomator XML dump into a slice of elements.
func parseUIHierarchy(data []byte) ([]uiElement, error) {
	var h uiHierarchy
	if err := xml.Unmarshal(data, &h); err != nil {
		return nil, fmt.Errorf("parse ui xml: %w", err)
	}
	var out []uiElement
	for _, n := range h.Nodes {
		flattenNode(n, &out)
	}
	return out, nil
}

// matchElements returns elements whose text, content-desc or resource-id match
// the query. When partial is true it uses case-insensitive substring matching;
// otherwise it requires an exact (case-insensitive) text/content-desc match.
func matchElements(els []uiElement, query string, partial bool) []uiElement {
	q := strings.ToLower(strings.TrimSpace(query))
	var res []uiElement
	for _, e := range els {
		t := strings.ToLower(e.Text)
		d := strings.ToLower(e.ContentDesc)
		r := strings.ToLower(e.ResourceID)
		var hit bool
		if partial {
			hit = q != "" && (strings.Contains(t, q) || strings.Contains(d, q) || strings.Contains(r, q))
		} else {
			hit = t == q || d == q
		}
		if hit {
			res = append(res, e)
		}
	}
	return res
}

// bestTapTarget picks which matched element to tap: the first clickable one
// with a usable center, else the first with a usable center.
func bestTapTarget(matches []uiElement) (uiElement, bool) {
	for _, e := range matches {
		if e.Clickable && (e.CenterX != 0 || e.CenterY != 0) {
			return e, true
		}
	}
	for _, e := range matches {
		if e.CenterX != 0 || e.CenterY != 0 {
			return e, true
		}
	}
	return uiElement{}, false
}

// dumpUIXML runs uiautomator on the device and returns the raw XML. It writes
// to /data/local/tmp (always writable by the shell user) then reads it back
// via exec-out so the bytes are not line-ending mangled.
func dumpUIXML(ctx context.Context, serial string, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = defaultExecTimeout
	}
	const remote = "/data/local/tmp/droidmcp_ui.xml"
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dump := exec.CommandContext(cctx, "adb", adbShellArgs(serial, "uiautomator", "dump", remote)...)
	if out, err := dump.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("uiautomator dump: %v: %s", err, strings.TrimSpace(string(out)))
	}
	data, err := adbExecOut(ctx, serial, timeout, "cat", remote)
	if err != nil {
		return nil, fmt.Errorf("read ui dump: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty UI dump (is the screen on, unlocked, with a foreground app?)")
	}
	return data, nil
}

// inputTextReplacer escapes text for `adb shell input text`: spaces become %s
// and characters special to the device shell are backslash-escaped. Non-ASCII
// is not handled here; use ui_paste_text for that.
var inputTextReplacer = strings.NewReplacer(
	" ", "%s",
	"\\", "\\\\",
	"\"", "\\\"",
	"'", "\\'",
	"`", "\\`",
	"$", "\\$",
	"&", "\\&",
	"|", "\\|",
	";", "\\;",
	"<", "\\<",
	">", "\\>",
	"(", "\\(",
	")", "\\)",
	"*", "\\*",
	"~", "\\~",
)

func escapeInputText(s string) string {
	return inputTextReplacer.Replace(s)
}

// keycodeAliases maps friendly names to Android keycodes for ui_keyevent.
var keycodeAliases = map[string]string{
	"home": "3", "back": "4", "menu": "82", "recents": "187", "app_switch": "187",
	"enter": "66", "tab": "61", "space": "62", "del": "67", "backspace": "67",
	"escape": "111", "esc": "111", "power": "26", "search": "84", "paste": "279",
	"volume_up": "24", "volume_down": "25", "mute": "164",
	"dpad_up": "19", "dpad_down": "20", "dpad_left": "21", "dpad_right": "22", "dpad_center": "23",
}

// resolveKeycode maps a friendly alias to a numeric keycode, or passes a
// numeric / KEYCODE_* value through unchanged.
func resolveKeycode(k string) string {
	k = strings.TrimSpace(k)
	if code, ok := keycodeAliases[strings.ToLower(k)]; ok {
		return code
	}
	return k
}

// componentRe extracts a package/activity component from dumpsys output.
var componentRe = regexp.MustCompile(`([A-Za-z0-9_.]+)/([A-Za-z0-9_.$]+)`)
