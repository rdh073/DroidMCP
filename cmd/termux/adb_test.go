package main

import "testing"

const sampleUIDump = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy rotation="0">
  <node index="0" text="" resource-id="" class="android.widget.FrameLayout" package="com.example" clickable="false" bounds="[0,0][1080,2400]">
    <node index="0" text="Settings" resource-id="com.example:id/title" class="android.widget.TextView" content-desc="" clickable="false" bounds="[40,100][300,160]"/>
    <node index="1" text="OK" resource-id="android:id/button1" class="android.widget.Button" content-desc="Confirm" clickable="true" bounds="[400,2000][680,2120]"/>
  </node>
</hierarchy>`

func TestParseBounds(t *testing.T) {
	x1, y1, x2, y2, ok := parseBounds("[400,2000][680,2120]")
	if !ok || x1 != 400 || y1 != 2000 || x2 != 680 || y2 != 2120 {
		t.Fatalf("parseBounds = %d,%d,%d,%d ok=%v", x1, y1, x2, y2, ok)
	}
	if _, _, _, _, ok := parseBounds("not-bounds"); ok {
		t.Fatal("expected parse failure on garbage")
	}
}

func TestBoundsCenter(t *testing.T) {
	cx, cy, ok := boundsCenter("[400,2000][680,2120]")
	if !ok || cx != 540 || cy != 2060 {
		t.Fatalf("boundsCenter = %d,%d ok=%v; want 540,2060", cx, cy, ok)
	}
}

func TestParseUIHierarchyAndMatch(t *testing.T) {
	els, err := parseUIHierarchy([]byte(sampleUIDump))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(els) != 3 {
		t.Fatalf("got %d elements, want 3", len(els))
	}

	// exact, case-insensitive text match
	exact := matchElements(els, "ok", false)
	if len(exact) != 1 || exact[0].Text != "OK" {
		t.Fatalf("exact match = %+v", exact)
	}

	// partial match against text (Settings contains "set")
	partial := matchElements(els, "set", true)
	if len(partial) != 1 || partial[0].Text != "Settings" {
		t.Fatalf("partial text match = %+v", partial)
	}

	// partial match against content-desc
	if got := matchElements(els, "confirm", true); len(got) != 1 || got[0].Text != "OK" {
		t.Fatalf("content-desc match = %+v", got)
	}

	// tap target should be the clickable button at its center
	target, ok := bestTapTarget(matchElements(els, "OK", false))
	if !ok || target.CenterX != 540 || target.CenterY != 2060 || !target.Clickable {
		t.Fatalf("bestTapTarget = %+v ok=%v", target, ok)
	}
}

func TestEscapeInputText(t *testing.T) {
	cases := map[string]string{
		"hello world": "hello%sworld",
		"a&b":         "a\\&b",
		"x(y)":        "x\\(y\\)",
		"plain":       "plain",
	}
	for in, want := range cases {
		if got := escapeInputText(in); got != want {
			t.Errorf("escapeInputText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveKeycode(t *testing.T) {
	cases := map[string]string{
		"home":          "3",
		"BACK":          "4",
		"recents":       "187",
		"66":            "66",
		"KEYCODE_ENTER": "KEYCODE_ENTER",
	}
	for in, want := range cases {
		if got := resolveKeycode(in); got != want {
			t.Errorf("resolveKeycode(%q) = %q, want %q", in, got, want)
		}
	}
}
