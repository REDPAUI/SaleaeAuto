// Package httpx 提供单会话与多会话 HTTP 服务共用的 JSON 编解码、错误响应
// 和回环地址校验。
package httpx

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// ErrorBody 是 API 统一的错误响应结构。
type ErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// DecodeJSON 读取并限制请求体大小，错误信息保持 API 现有文案。
func DecodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(nil, r.Body, 4<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("请求体不是有效的 JSON: %w", err)
	}
	return nil
}

// WriteJSON 输出缩进 JSON 响应。
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// WriteError 输出统一错误结构。
func WriteError(w http.ResponseWriter, status int, code, message string) {
	var body ErrorBody
	body.Error.Code = code
	body.Error.Message = message
	WriteJSON(w, status, body)
}

// LoopbackOnly 只允许本机回环地址访问；rejectMessage 保留各服务原有文案。
func LoopbackOnly(next http.Handler, rejectMessage string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			WriteError(w, http.StatusForbidden, "forbidden", "无法识别客户端地址")
			return
		}
		ip := net.ParseIP(host)
		if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			WriteError(w, http.StatusForbidden, "forbidden", rejectMessage)
			return
		}
		next.ServeHTTP(w, r)
	})
}
