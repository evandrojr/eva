package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
)

type BrowserManager struct {
	mu          sync.Mutex
	allocCtx    context.Context
	allocCancel context.CancelFunc
	taskCtx     context.Context
	taskCancel  context.CancelFunc
	lastUsed    time.Time
	closed      bool
}

func findBrowserPath() string {
	paths := []string{
		"/usr/bin/google-chrome-stable",
		"/usr/bin/google-chrome",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/snap/bin/chromium",
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "/usr/bin/google-chrome"
}

func (bm *BrowserManager) ensureBrowser(ctx context.Context) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	if !bm.closed && bm.taskCtx != nil {
		select {
		case <-bm.taskCtx.Done():
			bm.closed = true
		default:
			bm.lastUsed = time.Now()
			return nil
		}
	}

	browserPath := findBrowserPath()
	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(browserPath),
		chromedp.Headless,
		chromedp.NoSandbox,
		chromedp.DisableGPU,
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-web-security", true),
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, opts...)
	taskCtx, taskCancel := chromedp.NewContext(allocCtx)

	if bm.allocCancel != nil {
		bm.allocCancel()
	}
	if bm.taskCancel != nil {
		bm.taskCancel()
	}
	bm.allocCtx = allocCtx
	bm.allocCancel = allocCancel
	bm.taskCtx = taskCtx
	bm.taskCancel = taskCancel
	bm.closed = false
	bm.lastUsed = time.Now()

	return nil
}

func (bm *BrowserManager) Close() {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	if bm.closed {
		return
	}
	bm.closed = true
	if bm.taskCancel != nil {
		bm.taskCancel()
	}
	if bm.allocCancel != nil {
		bm.allocCancel()
	}
}

func (bm *BrowserManager) Navigate(url, waitSelector string, timeout time.Duration) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	var actions []chromedp.Action
	actions = append(actions, chromedp.Navigate(url))
	if waitSelector != "" {
		actions = append(actions, chromedp.WaitReady(waitSelector))
	} else {
		actions = append(actions, chromedp.WaitReady("body"))
	}

	err := chromedp.Run(ctx, actions...)
	if err != nil {
		return "", fmt.Errorf("navigate failed: %w", err)
	}
	return fmt.Sprintf("Navigated to %s successfully", url), nil
}

func (bm *BrowserManager) Click(selector string, index int) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	err := chromedp.Run(ctx,
		chromedp.WaitVisible(selector),
		chromedp.Click(selector, chromedp.NodeVisible),
	)
	if err != nil {
		return fmt.Errorf("click failed on %q: %w", selector, err)
	}
	return nil
}

func (bm *BrowserManager) Type(selector, text string, clearFirst bool) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	var actions []chromedp.Action
	actions = append(actions, chromedp.WaitVisible(selector))
	if clearFirst {
		actions = append(actions, chromedp.Clear(selector))
	}
	actions = append(actions, chromedp.SendKeys(selector, text, chromedp.NodeVisible))

	err := chromedp.Run(ctx, actions...)
	if err != nil {
		return fmt.Errorf("type failed on %q: %w", selector, err)
	}
	return nil
}

func (bm *BrowserManager) ExtractText(selector string) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	js := fmt.Sprintf(`Array.from(document.querySelectorAll('%s')).map(el => el.textContent.trim())`, strings.ReplaceAll(selector, `'`, `\'`))
	var result []string
	err := chromedp.Run(ctx, chromedp.Evaluate(js, &result))
	if err != nil {
		// fallback: try single text extraction
		var text string
		err = chromedp.Run(ctx,
			chromedp.WaitVisible(selector),
			chromedp.Text(selector, &text, chromedp.ByQuery, chromedp.NodeVisible),
		)
		if err != nil {
			return "", fmt.Errorf("extract text from %q failed: %w", selector, err)
		}
		return text, nil
	}

	var sb strings.Builder
	for i, t := range result {
		sb.WriteString(fmt.Sprintf("[%d] %s\n", i, t))
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

func (bm *BrowserManager) ExtractAttr(selector, attr string) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	js := fmt.Sprintf(`Array.from(document.querySelectorAll('%s')).map(el => el.getAttribute('%s'))`, strings.ReplaceAll(selector, `'`, `\'`), attr)
	var result []any
	err := chromedp.Run(ctx, chromedp.Evaluate(js, &result))
	if err != nil {
		// fallback: try single attribute extraction
		var val string
		err = chromedp.Run(ctx,
			chromedp.WaitVisible(selector),
			chromedp.AttributeValue(selector, attr, &val, nil, chromedp.ByQuery, chromedp.NodeVisible),
		)
		if err != nil {
			return "", fmt.Errorf("extract attribute %q from %q failed: %w", attr, selector, err)
		}
		return fmt.Sprintf("%s: %s", attr, val), nil
	}

	var sb strings.Builder
	for i, v := range result {
		sb.WriteString(fmt.Sprintf("[%d] %s\n", i, v))
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

func (bm *BrowserManager) GetHTML(selector string, outer bool) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	sel := "html"
	if selector != "" {
		sel = selector
	}

	var html string
	var err error
	if outer {
		err = chromedp.Run(ctx, chromedp.OuterHTML(sel, &html, chromedp.ByQuery))
	} else {
		err = chromedp.Run(ctx, chromedp.InnerHTML(sel, &html, chromedp.ByQuery))
	}
	if err != nil {
		return "", fmt.Errorf("get HTML failed: %w", err)
	}
	return html, nil
}

func (bm *BrowserManager) Evaluate(expression string) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	var result string
	err := chromedp.Run(ctx, chromedp.Evaluate(expression, &result))
	if err != nil {
		return "", fmt.Errorf("evaluate JS failed: %w", err)
	}
	return result, nil
}

func (bm *BrowserManager) Screenshot(selector string, fullPage bool) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	var buf []byte
	var err error

	if fullPage {
		var width, height float64
		err = chromedp.Run(ctx,
			chromedp.Evaluate(`document.documentElement.scrollWidth`, &width),
			chromedp.Evaluate(`document.documentElement.scrollHeight`, &height),
			chromedp.EmulateViewport(int64(width), int64(height)),
			chromedp.CaptureScreenshot(&buf),
		)
	} else if selector != "" {
		err = chromedp.Run(ctx,
			chromedp.WaitVisible(selector),
			chromedp.Screenshot(selector, &buf, chromedp.NodeVisible),
		)
	} else {
		err = chromedp.Run(ctx, chromedp.CaptureScreenshot(&buf))
	}
	if err != nil {
		return "", fmt.Errorf("screenshot failed: %w", err)
	}

	return base64.StdEncoding.EncodeToString(buf), nil
}

func (bm *BrowserManager) ScreenshotToFile(selector string, fullPage bool, path string) (string, error) {
	encoded, err := bm.Screenshot(selector, fullPage)
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return "", fmt.Errorf("save screenshot failed: %w", err)
	}
	return fmt.Sprintf("Screenshot saved to %s (%d bytes)", path, len(data)), nil
}

func (bm *BrowserManager) SelectOption(selector, value, label string) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	if value != "" {
		return chromedp.Run(ctx,
			chromedp.WaitVisible(selector),
			chromedp.SetValue(selector, value),
		)
	}
	if label != "" {
		return chromedp.Run(ctx,
			chromedp.WaitVisible(selector),
			chromedp.SetValue(selector, label),
		)
	}
	return fmt.Errorf("provide value or label for select %q", selector)
}

func (bm *BrowserManager) WaitVisible(selector string) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	return chromedp.Run(ctx, chromedp.WaitVisible(selector))
}

func (bm *BrowserManager) WaitHidden(selector string) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	return chromedp.Run(ctx, chromedp.WaitNotPresent(selector))
}

func (bm *BrowserManager) NewTab(url string) (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.allocCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	allocCtx := bm.allocCtx
	bm.mu.Unlock()

	newCtx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	if url != "" {
		err := chromedp.Run(newCtx, chromedp.Navigate(url))
		if err != nil {
			return "", fmt.Errorf("new tab navigate failed: %w", err)
		}
	}
	return "New tab created", nil
}

func (bm *BrowserManager) ListCookies() (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	var cookieStr string
	err := chromedp.Run(ctx,
		chromedp.Evaluate("document.cookie", &cookieStr),
	)
	if err != nil {
		return "", fmt.Errorf("list cookies failed: %w", err)
	}
	return fmt.Sprintf("Cookies: %s", cookieStr), nil
}

func (bm *BrowserManager) ClearCookies() error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	err := chromedp.Run(ctx,
		chromedp.Evaluate(`(function(){document.cookie.split(';').forEach(function(c){document.cookie=c.trim().split('=')[0]+'=;expires=Thu, 01 Jan 1970 00:00:00 UTC;path=/'})})()`, nil),
	)
	if err != nil {
		return fmt.Errorf("clear cookies failed: %w", err)
	}
	return nil
}

func (bm *BrowserManager) ScrollIntoView(selector string) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	return chromedp.Run(ctx,
		chromedp.WaitVisible(selector),
		chromedp.ScrollIntoView(selector),
	)
}

func (bm *BrowserManager) ScrollBy(x, y int) error {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	js := fmt.Sprintf("window.scrollBy(%d, %d)", x, y)
	return chromedp.Run(ctx, chromedp.Evaluate(js, nil))
}

func (bm *BrowserManager) ListInteractiveElements() (string, error) {
	bm.mu.Lock()
	if bm.closed || bm.taskCtx == nil {
		bm.mu.Unlock()
		return "", fmt.Errorf("browser not started")
	}
	ctx := bm.taskCtx
	bm.mu.Unlock()

	js := `(function() {
  // Generate a CSS selector for an element
  function getSelector(el) {
    if (el.id) return '#' + CSS.escape(el.id);
    var path = [];
    while (el && el.nodeType === 1) {
      var selector = el.tagName.toLowerCase();
      if (el.id) { path.unshift('#' + CSS.escape(el.id)); break; }
      if (el.className && typeof el.className === 'string') {
        var classes = el.className.trim().split(/\\s+/).filter(function(c) { return c.length > 0; });
        if (classes.length > 0) {
          selector += '.' + classes.map(function(c) { return CSS.escape(c); }).join('.');
        }
      }
      var parent = el.parentElement;
      if (parent) {
        var siblings = Array.from(parent.children).filter(function(s) { return s.tagName === el.tagName; });
        if (siblings.length > 1) {
          var idx = siblings.indexOf(el) + 1;
          selector += ':nth-of-type(' + idx + ')';
        }
      }
      path.unshift(selector);
      el = el.parentElement;
    }
    return path.join(' > ');
  }

  // Collect interactive elements
  var elements = [];
  var selectors = 'a[href], button, input:not([type=hidden]), select, textarea, [role=button], [tabindex]:not([tabindex=-1])';
  document.querySelectorAll(selectors).forEach(function(el) {
    var tag = el.tagName.toLowerCase();
    var type = el.type || '';
    var text = (el.textContent || '').trim().substring(0, 120);
    var placeholder = el.placeholder || '';
    var name = el.name || '';
    var href = el.href || '';
    var value = el.value || '';
    var selector = getSelector(el);
    elements.push({
      tag: tag + (type ? '[' + type + ']' : ''),
      text: text,
      selector: selector,
      attr: (name ? 'name=' + name : '') + (placeholder ? ' placeholder=' + placeholder : '') + (href ? ' href=' + href : '') + (value && tag === 'input' ? ' value=' + value : '')
    });
  });
  return JSON.stringify(elements, null, 2);
})()`

	var result string
	err := chromedp.Run(ctx, chromedp.Evaluate(js, &result))
	if err != nil {
		return "", fmt.Errorf("list elements failed: %w", err)
	}
	return result, nil
}

func getBrowserArgs(fn map[string]any) map[string]any {
	args := make(map[string]any)
	switch a := fn["arguments"].(type) {
	case string:
		json.Unmarshal([]byte(a), &args)
	case map[string]any:
		args = a
	}
	return args
}
