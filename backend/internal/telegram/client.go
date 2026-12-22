package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type API interface {
	GetMe(ctx context.Context) (*BotUser, error)
	GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error)
	SendMessage(ctx context.Context, chatID int64, text string, replyMarkup any) error
	SendMessageInTopic(ctx context.Context, chatID, threadID int64, text string, replyMarkup any) error
	SendMessageInTopicWithID(ctx context.Context, chatID, threadID int64, text string, replyMarkup any) (int64, error)
	EditMessageText(ctx context.Context, chatID, messageID int64, text string) error
	SendDocumentInTopic(ctx context.Context, chatID, threadID int64, filename string, content []byte, caption string) (int64, error)
	EditMessageMediaDocument(ctx context.Context, chatID, messageID int64, filename string, content []byte, caption string) (int64, error)
	AnswerCallbackQuery(ctx context.Context, callbackID string, text string) error
}

type BotUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type TgUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type Message struct {
	MessageID       int64   `json:"message_id"`
	MessageThreadID int64   `json:"message_thread_id,omitempty"`
	From            *TgUser `json:"from"`
	Chat            Chat    `json:"chat"`
	Text            string  `json:"text"`
}

type CallbackQuery struct {
	ID      string   `json:"id"`
	From    *TgUser  `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
}

type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

type KeyboardButton struct {
	Text string `json:"text"`
}

type ReplyKeyboardMarkup struct {
	Keyboard       [][]KeyboardButton `json:"keyboard"`
	ResizeKeyboard bool               `json:"resize_keyboard,omitempty"`
}

type HTTPClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewHTTPClient(token string) *HTTPClient {
	return NewHTTPClientWithBase("https://api.telegram.org", token)
}

func NewHTTPClientWithBase(baseURL, token string) *HTTPClient {
	return &HTTPClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   strings.TrimSpace(token),
		client:  &http.Client{Timeout: 40 * time.Second},
	}
}

func (c *HTTPClient) redactError(err error) error {
	if err == nil || c.token == "" {
		return err
	}
	msg := err.Error()
	if !strings.Contains(msg, c.token) {
		return err
	}
	return errors.New(strings.ReplaceAll(msg, c.token, "[REDACTED]"))
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

func (c *HTTPClient) do(ctx context.Context, method string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	url := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return c.redactError(err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return c.redactError(err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return c.redactError(err)
	}
	var env apiResponse
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("telegram decode %s (status %d): %w", method, resp.StatusCode, err)
	}
	if !env.OK {
		return fmt.Errorf("telegram error %s: %s", method, env.Description)
	}
	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("telegram decode result %s: %w", method, err)
		}
	}
	return nil
}

func (c *HTTPClient) GetMe(ctx context.Context) (*BotUser, error) {
	var u BotUser
	if err := c.do(ctx, "getMe", map[string]any{}, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (c *HTTPClient) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	var updates []Update
	err := c.do(ctx, "getUpdates", map[string]any{
		"offset":  offset,
		"timeout": timeoutSec,
	}, &updates)
	return updates, err
}

func (c *HTTPClient) SendMessage(ctx context.Context, chatID int64, text string, replyMarkup any) error {
	return c.SendMessageInTopic(ctx, chatID, 0, text, replyMarkup)
}

func (c *HTTPClient) SendMessageInTopic(ctx context.Context, chatID, threadID int64, text string, replyMarkup any) error {
	_, err := c.SendMessageInTopicWithID(ctx, chatID, threadID, text, replyMarkup)
	return err
}

func (c *HTTPClient) SendMessageInTopicWithID(ctx context.Context, chatID, threadID int64, text string, replyMarkup any) (int64, error) {
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	if threadID > 0 {
		payload["message_thread_id"] = threadID
	}
	if replyMarkup != nil {
		payload["reply_markup"] = replyMarkup
	}
	var msg Message
	if err := c.do(ctx, "sendMessage", payload, &msg); err != nil {
		return 0, err
	}
	return msg.MessageID, nil
}

func (c *HTTPClient) EditMessageText(ctx context.Context, chatID, messageID int64, text string) error {
	payload := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
	}
	return c.do(ctx, "editMessageText", payload, nil)
}

func (c *HTTPClient) doMultipart(ctx context.Context, method string, contentType string, body []byte, out any) error {
	url := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return c.redactError(err)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := c.client.Do(req)
	if err != nil {
		return c.redactError(err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return c.redactError(err)
	}
	var env apiResponse
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("telegram decode %s (status %d): %w", method, resp.StatusCode, err)
	}
	if !env.OK {
		return fmt.Errorf("telegram error %s: %s", method, env.Description)
	}
	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("telegram decode result %s: %w", method, err)
		}
	}
	return nil
}

func (c *HTTPClient) SendDocumentInTopic(ctx context.Context, chatID, threadID int64, filename string, content []byte, caption string) (int64, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	if threadID > 0 {
		_ = mw.WriteField("message_thread_id", strconv.FormatInt(threadID, 10))
	}
	if caption != "" {
		_ = mw.WriteField("caption", caption)
	}
	fw, err := mw.CreateFormFile("document", filename)
	if err != nil {
		return 0, err
	}
	if _, err := fw.Write(content); err != nil {
		return 0, err
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}

	var msg Message
	if err := c.doMultipart(ctx, "sendDocument", mw.FormDataContentType(), buf.Bytes(), &msg); err != nil {
		return 0, err
	}
	return msg.MessageID, nil
}

func (c *HTTPClient) EditMessageMediaDocument(ctx context.Context, chatID, messageID int64, filename string, content []byte, caption string) (int64, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	_ = mw.WriteField("message_id", strconv.FormatInt(messageID, 10))
	mediaJSON, err := json.Marshal(map[string]any{
		"type":    "document",
		"media":   "attach://document",
		"caption": caption,
	})
	if err != nil {
		return 0, err
	}
	_ = mw.WriteField("media", string(mediaJSON))
	fw, err := mw.CreateFormFile("document", filename)
	if err != nil {
		return 0, err
	}
	if _, err := fw.Write(content); err != nil {
		return 0, err
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}

	var msg Message
	if err := c.doMultipart(ctx, "editMessageMedia", mw.FormDataContentType(), buf.Bytes(), &msg); err != nil {
		return 0, err
	}
	if msg.MessageID > 0 {
		return msg.MessageID, nil
	}
	return messageID, nil
}

func (c *HTTPClient) AnswerCallbackQuery(ctx context.Context, callbackID string, text string) error {
	return c.do(ctx, "answerCallbackQuery", map[string]any{
		"callback_query_id": callbackID,
		"text":              text,
	}, nil)
}
