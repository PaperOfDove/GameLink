package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Response 是全部控制响应的统一 JSON 信封；响应帧类型 = 请求类型 | 0x80，帧载荷即该 JSON。
//
// 成功：{"id":1,"ok":true,"data":{...}}
// 失败：{"id":1,"ok":false,"error":{"code":"INVITE_EXPIRED","message":"...","retry_after_ms":0}}
type Response struct {
	ID    uint64          `json:"id"`
	OK    bool            `json:"ok"`
	Error *APIError       `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// RequestFrame 将请求结构序列化为 JSON 请求帧（类型必须为请求类型）。
func RequestFrame(reqType MessageType, req any) (Frame, error) {
	if !reqType.IsRequest() {
		return Frame{}, fmt.Errorf("protocol: message type %s is not a request", reqType)
	}
	b, err := json.Marshal(req)
	if err != nil {
		return Frame{}, fmt.Errorf("protocol: marshal request %s: %w", reqType, err)
	}
	if len(b) > MaxControlPayload {
		return Frame{}, fmt.Errorf("%w: request payload %d exceeds %d", ErrFrameTooLarge, len(b), MaxControlPayload)
	}
	return Frame{Type: reqType, Payload: b}, nil
}

// OKFrame 构造成功响应帧：data 序列化到 data 字段；data 为 nil 时省略 data。
func OKFrame(reqType MessageType, id uint64, data any) (Frame, error) {
	if !reqType.IsRequest() {
		return Frame{}, fmt.Errorf("protocol: message type %s is not a request", reqType)
	}
	resp := Response{ID: id, OK: true}
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			return Frame{}, fmt.Errorf("protocol: marshal %s response data: %w", reqType, err)
		}
		resp.Data = raw
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return Frame{}, fmt.Errorf("protocol: marshal %s response: %w", reqType, err)
	}
	if len(b) > MaxControlPayload {
		return Frame{}, fmt.Errorf("%w: response payload %d exceeds %d", ErrFrameTooLarge, len(b), MaxControlPayload)
	}
	return Frame{Type: reqType.ResponseType(), Payload: b}, nil
}

// ErrorResponseFrame 构造失败响应帧。reqType 非请求类型时返回零值 Frame。
func ErrorResponseFrame(reqType MessageType, id uint64, apiErr *APIError) Frame {
	if !reqType.IsRequest() {
		return Frame{}
	}
	if apiErr == nil {
		apiErr = &APIError{Code: CodeInternal}
	}
	b, err := json.Marshal(Response{ID: id, OK: false, Error: apiErr})
	if err != nil {
		b = []byte(fmt.Sprintf(`{"id":%d,"ok":false,"error":{"code":"INTERNAL"}}`, id))
	}
	return Frame{Type: reqType.ResponseType(), Payload: b}
}

// ErrorFrame 是 ErrorResponseFrame 的便捷形式。
func ErrorFrame(reqType MessageType, id uint64, code, message string) Frame {
	return ErrorResponseFrame(reqType, id, &APIError{Code: code, Message: message})
}

// ParseResponse 解析响应帧信封。帧类型不是响应类型或 JSON 非法时返回包装 ErrMalformedFrame 的错误。
func ParseResponse(f Frame) (*Response, error) {
	if !f.Type.IsResponse() {
		return nil, fmt.Errorf("%w: frame type %s is not a response", ErrMalformedFrame, f.Type)
	}
	var r Response
	if err := json.Unmarshal(f.Payload, &r); err != nil {
		return nil, fmt.Errorf("%w: response JSON: %v", ErrMalformedFrame, err)
	}
	if !r.OK && r.Error == nil {
		return nil, fmt.Errorf("%w: error response missing error object", ErrMalformedFrame)
	}
	return &r, nil
}

// DecodeData 在成功响应时把 data 解码到 dst；失败响应返回 *APIError（可 errors.As 取出）。
func (r *Response) DecodeData(dst any) error {
	if r == nil {
		return errors.New("protocol: nil response")
	}
	if !r.OK {
		if r.Error != nil {
			return r.Error
		}
		return &APIError{Code: CodeInternal, Message: "error response without details"}
	}
	if len(r.Data) == 0 || string(r.Data) == "null" {
		return fmt.Errorf("%w: successful response missing data", ErrMalformedFrame)
	}
	if dst == nil {
		return nil
	}
	if err := json.Unmarshal(r.Data, dst); err != nil {
		return fmt.Errorf("%w: response data: %v", ErrMalformedFrame, err)
	}
	return nil
}

// DataAs 是 DecodeData 的泛型便捷形式。
func DataAs[T any](r *Response) (T, error) {
	var out T
	err := r.DecodeData(&out)
	return out, err
}

// DecodePayload 把帧载荷解析为 JSON 到 dst（用于请求帧、事件帧与前导帧）。
func DecodePayload(f Frame, dst any) error {
	if err := json.Unmarshal(f.Payload, dst); err != nil {
		return fmt.Errorf("%w: %s payload: %v", ErrMalformedFrame, f.Type, err)
	}
	return nil
}
