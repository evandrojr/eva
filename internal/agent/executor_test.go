package agent

import (
"os"
"strings"
"testing"
)

// --- execBash ---

func TestExecBash_Success(t *testing.T) {
a := &Agent{cfg: Config{}}
out, err := a.execBash("echo hello")
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if !strings.Contains(out, "hello") {
t.Errorf("output %q does not contain 'hello'", out)
}
}

func TestExecBash_InvalidCommand(t *testing.T) {
a := &Agent{cfg: Config{}}
_, err := a.execBash("nonexistentcmd123")
if err == nil {
t.Error("expected error for invalid command")
}
}

// --- createFile / editFile ---

func TestCreateFile(t *testing.T) {
a := &Agent{}
path := t.TempDir() + "/test.txt"
err := a.createFile(path, "hello world")
if err != nil {
t.Fatalf("createFile() error = %v", err)
}
data, _ := os.ReadFile(path)
if string(data) != "hello world" {
t.Errorf("got %q, want %q", string(data), "hello world")
}
}

func TestEditFile_Success(t *testing.T) {
a := &Agent{}
path := t.TempDir() + "/test.txt"
os.WriteFile(path, []byte("hello world"), 0644)
err := a.editFile(path, "hello world", "hello go")
if err != nil {
t.Fatalf("editFile() error = %v", err)
}
data, _ := os.ReadFile(path)
if string(data) != "hello go" {
t.Errorf("got %q, want %q", string(data), "hello go")
}
}

func TestEditFile_OldStrNotFound(t *testing.T) {
a := &Agent{}
path := t.TempDir() + "/test.txt"
os.WriteFile(path, []byte("hello world"), 0644)
err := a.editFile(path, "does not exist", "replacement")
if err == nil {
t.Error("expected error when oldStr not found, got nil")
}
}

// --- executeCommand: permissions ---

func TestExecuteCommand_BashDenied(t *testing.T) {
a := &Agent{cfg: Config{PermExec: false}}
_, err := a.executeCommand(Command{Type: "bash", Command: "echo hi"}, true)
if err == nil || !strings.Contains(err.Error(), "shell execution not allowed") {
t.Errorf("expected permission error, got %v", err)
}
}

func TestExecuteCommand_BashAllowed(t *testing.T) {
a := &Agent{cfg: Config{PermExec: true, Yes: true}}
result, err := a.executeCommand(Command{Type: "bash", Command: "echo allowed"}, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if !strings.Contains(result, "allowed") {
t.Errorf("result %q does not contain 'allowed'", result)
}
}

func TestExecuteCommand_ReadFileDenied(t *testing.T) {
a := &Agent{cfg: Config{PermRead: false}}
_, err := a.executeCommand(Command{Type: "read_file", Path: "/tmp/x"}, true)
if err == nil || !strings.Contains(err.Error(), "file read not allowed") {
t.Errorf("expected read denied, got %v", err)
}
}

func TestExecuteCommand_ReadFileAllowed(t *testing.T) {
path := t.TempDir() + "/hello.txt"
os.WriteFile(path, []byte("file content"), 0644)
a := &Agent{cfg: Config{PermRead: true}}
result, err := a.executeCommand(Command{Type: "read_file", Path: path}, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if !strings.Contains(result, "file content") {
t.Errorf("result %q does not contain file content", result)
}
}

func TestExecuteCommand_CreateFileDenied(t *testing.T) {
a := &Agent{cfg: Config{PermWrite: false}}
_, err := a.executeCommand(Command{Type: "create_file", Path: "/tmp/x", Content: "data"}, true)
if err == nil || !strings.Contains(err.Error(), "file write not allowed") {
t.Errorf("expected write denied, got %v", err)
}
}

func TestExecuteCommand_EditFileDenied(t *testing.T) {
a := &Agent{cfg: Config{PermWrite: false}}
_, err := a.executeCommand(Command{Type: "edit_file", Path: "/tmp/x", Old: "a", New: "b"}, true)
if err == nil || !strings.Contains(err.Error(), "file write not allowed") {
t.Errorf("expected write denied, got %v", err)
}
}

func TestExecuteCommand_DeleteFileDenied(t *testing.T) {
a := &Agent{cfg: Config{PermDelete: false}}
_, err := a.executeCommand(Command{Type: "delete_file", Path: "/tmp/x"}, true)
if err == nil || !strings.Contains(err.Error(), "file delete not allowed") {
t.Errorf("expected delete denied, got %v", err)
}
}

func TestExecuteCommand_UnknownType(t *testing.T) {
a := &Agent{cfg: Config{}}
_, err := a.executeCommand(Command{Type: "fly_to_moon"}, true)
if err == nil || !strings.Contains(err.Error(), "unknown command type") {
t.Errorf("expected unknown type error, got %v", err)
}
}

// --- handleResponse JSON varieties ---

func TestHandleResponse_TextContent(t *testing.T) {
a := &Agent{cfg: Config{}}
resp := `{"choices":[{"message":{"content":"Hello world"}}]}`
hasMore, toolResult, err := a.handleResponse([]byte(resp), false, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if hasMore {
t.Error("hasMore should be false for text response")
}
if toolResult != "" {
t.Errorf("toolResult should be empty, got %q", toolResult)
}
}

func TestHandleResponse_EmptyContent(t *testing.T) {
a := &Agent{cfg: Config{}}
resp := `{"choices":[{"message":{"content":""}}]}`
hasMore, _, err := a.handleResponse([]byte(resp), false, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if hasMore {
t.Error("hasMore should be false for empty content")
}
}

func TestHandleResponse_MalformedJSON(t *testing.T) {
a := &Agent{cfg: Config{}}
_, _, err := a.handleResponse([]byte("{bad json"), false, true)
if err == nil {
t.Error("expected error for malformed JSON")
}
}

func TestHandleResponse_EmptyChoices(t *testing.T) {
a := &Agent{cfg: Config{}}
_, _, err := a.handleResponse([]byte(`{"choices":[]}`), false, true)
if err == nil || !strings.Contains(err.Error(), "no response") {
t.Errorf("expected 'no response', got %v", err)
}
}

func TestHandleResponse_NoChoicesKey(t *testing.T) {
a := &Agent{cfg: Config{}}
_, _, err := a.handleResponse([]byte(`{"model":"gpt-4"}`), false, true)
if err == nil {
t.Error("expected error when choices missing")
}
}

func TestHandleResponse_ToolCallBashAllowed(t *testing.T) {
a := &Agent{cfg: Config{PermExec: true, Yes: true}}
resp := `{"choices":[{"message":{"tool_calls":[{"id":"call_1","type":"function","function":{"name":"execute","arguments":"{\"commands\":[{\"type\":\"bash\",\"command\":\"echo from_tool\"}]}"}}]}}]}`
hasMore, toolResult, err := a.handleResponse([]byte(resp), false, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if !hasMore {
t.Error("hasMore should be true for tool call")
}
if !strings.Contains(toolResult, "from_tool") {
t.Errorf("toolResult %q should contain 'from_tool'", toolResult)
}
}

func TestHandleResponse_ToolCallBashDenied(t *testing.T) {
a := &Agent{cfg: Config{PermExec: false}}
resp := `{"choices":[{"message":{"tool_calls":[{"id":"call_2","type":"function","function":{"name":"execute","arguments":"{\"commands\":[{\"type\":\"bash\",\"command\":\"rm -rf /\"}]}"}}]}}]}`
hasMore, toolResult, err := a.handleResponse([]byte(resp), false, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if !hasMore {
t.Error("hasMore should be true even when permission denied")
}
if !strings.Contains(toolResult, "shell execution not allowed") {
t.Errorf("toolResult %q should contain permission error", toolResult)
}
}

func TestHandleResponse_WebsearchDenied(t *testing.T) {
a := &Agent{cfg: Config{PermInternet: false}}
resp := `{"choices":[{"message":{"tool_calls":[{"id":"call_3","type":"function","function":{"name":"websearch","arguments":"{\"query\":\"golang\"}"}}]}}]}`
hasMore, toolResult, err := a.handleResponse([]byte(resp), false, true)
if err != nil {
t.Fatalf("unexpected error: %v", err)
}
if !hasMore {
t.Error("hasMore should be true for tool call")
}
if !strings.Contains(toolResult, "Internet access not allowed") {
t.Errorf("toolResult %q should contain internet denial", toolResult)
}
}

// --- structs ---

func TestCommand_Fields(t *testing.T) {
cmd := Command{Type: "bash", Command: "ls"}
if cmd.Type != "bash" || cmd.Command != "ls" {
t.Errorf("unexpected values: %+v", cmd)
}
}

func TestMessage_Fields(t *testing.T) {
msg := Message{
Role:             "assistant",
Content:          "test",
ToolCallID:       "call_123",
ToolCallFunction: "websearch",
}
if msg.Role != "assistant" || msg.ToolCallFunction != "websearch" {
t.Errorf("unexpected values: %+v", msg)
}
}

// --- benchmark ---

func BenchmarkExecBash(b *testing.B) {
a := &Agent{cfg: Config{PermExec: true, Yes: true}}
for i := 0; i < b.N; i++ {
a.execBash("echo test")
}
}

// --- reminders tool ---

func TestHandleResponse_RemindersTool(t *testing.T) {
	var got map[string]any
	a := &Agent{cfg: Config{
		RemindersTool: func(args map[string]any) (string, error) {
			got = args
			return "lembrete confirmado", nil
		},
	}}
	resp := `{"choices":[{"message":{"tool_calls":[{"id":"call1","function":{"name":"reminders","arguments":"{\"action\":\"ack\",\"id\":\"mae-08h\"}"}}]}}]}`
	hasMore, toolResult, err := a.handleResponse([]byte(resp), false, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !hasMore || toolResult != "lembrete confirmado" {
		t.Fatalf("hasMore=%v toolResult=%q", hasMore, toolResult)
	}
	if got["action"] != "ack" || got["id"] != "mae-08h" {
		t.Errorf("args recebidos: %#v", got)
	}
	if len(a.messages) == 0 || a.messages[len(a.messages)-1].ToolCallFunction != "reminders" {
		t.Errorf("mensagem da ferramenta não registrada: %#v", a.messages)
	}
}

func TestHandleResponse_RemindersToolNotConfigured(t *testing.T) {
	a := &Agent{cfg: Config{}}
	resp := `{"choices":[{"message":{"tool_calls":[{"id":"call1","function":{"name":"reminders","arguments":"{}"}}]}}]}`
	_, toolResult, err := a.handleResponse([]byte(resp), false, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(toolResult, "not configured") {
		t.Errorf("toolResult=%q", toolResult)
	}
}
