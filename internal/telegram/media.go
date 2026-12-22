package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
)

// maxDownload é o limite de download de bots do Telegram (20 MB).
const maxDownload = 20 << 20

// SendVoice envia uma mensagem de voz (ogg/opus). A legenda vai em texto puro.
func (b *Bot) SendVoice(chatID int64, filename string, ogg []byte, durationSec int, caption string) error {
	fields := map[string]string{"chat_id": strconv.FormatInt(chatID, 10)}
	if durationSec > 0 {
		fields["duration"] = strconv.Itoa(durationSec)
	}
	if c := SanitizeText(caption); c != "" {
		fields["caption"] = c
	}
	return b.upload("sendVoice", fields, "voice", filename, "audio/ogg", ogg)
}

// SendDocument envia um arquivo qualquer (reserva quando não há ogg/opus).
func (b *Bot) SendDocument(chatID int64, filename string, data []byte, caption string) error {
	fields := map[string]string{"chat_id": strconv.FormatInt(chatID, 10)}
	if c := SanitizeText(caption); c != "" {
		fields["caption"] = c
	}
	return b.upload("sendDocument", fields, "document", filename, "application/octet-stream", data)
}

func (b *Bot) upload(method string, fields map[string]string, fileField, filename, ctype string, data []byte) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return err
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, fileField, filename))
	h.Set("Content-Type", ctype)
	part, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	part.Write(data)
	w.Close()
	req, err := http.NewRequest("POST", apiBase+b.token+"/"+method, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := ipv4Client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %s", method, b.scrub(err.Error()))
	}
	defer resp.Body.Close()
	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if ok, _ := result["ok"].(bool); !ok {
		desc, _ := result["description"].(string)
		return fmt.Errorf("telegram API error: %s", desc)
	}
	return nil
}

// DownloadFile baixa um arquivo recebido (voz, áudio) pelo file_id.
func (b *Bot) DownloadFile(fileID string) ([]byte, error) {
	resp, err := b.apiCall("getFile", map[string]any{"file_id": fileID})
	if err != nil {
		return nil, err
	}
	res, _ := resp["result"].(map[string]any)
	path, _ := res["file_path"].(string)
	if path == "" {
		return nil, fmt.Errorf("getFile sem file_path")
	}
	r, err := ipv4Client.Get("https://api.telegram.org/file/bot" + b.token + "/" + path)
	if err != nil {
		return nil, fmt.Errorf("download: %s", b.scrub(err.Error()))
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("download: HTTP %d", r.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDownload {
		return nil, fmt.Errorf("arquivo maior que 20 MB")
	}
	return data, nil
}

// scrub tira o token de mensagens de erro (a URL da API o contém).
func (b *Bot) scrub(s string) string {
	if b.token == "" {
		return s
	}
	return string(bytes.ReplaceAll([]byte(s), []byte(b.token), []byte("<token>")))
}
