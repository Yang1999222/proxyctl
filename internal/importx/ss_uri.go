package importx

import (
	"encoding/base64"
	"fmt"
	"strings"
)

func decodeSSCredentials(userinfo string) (method, password string, err error) {
	userinfo = strings.TrimSpace(userinfo)
	if userinfo == "" {
		return "", "", fmt.Errorf("ss 缺少认证段")
	}
	if strings.Contains(userinfo, ":") {
		method, password, _ = strings.Cut(userinfo, ":")
		return strings.TrimSpace(method), password, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(userinfo)
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(userinfo)
	}
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(userinfo)
	}
	if err != nil {
		return "", "", fmt.Errorf("ss 认证段无法解码")
	}
	method, password, ok := strings.Cut(string(raw), ":")
	if !ok || method == "" {
		return "", "", fmt.Errorf("ss 认证段格式无效")
	}
	return method, password, nil
}