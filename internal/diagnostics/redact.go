package diagnostics

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"regexp"
	"strings"
)

// MaskAddress keeps the first and last three characters when they do not
// disclose the entire address.
func MaskAddress(address string) string {
	if address == "" {
		return ""
	}
	characters := []rune(address)
	if len(characters) <= 6 {
		return "***"
	}
	return string(characters[:3]) + "***" + string(characters[len(characters)-3:])
}

// Match host:port values emitted by the tunnel, including older log segments.
var loggedAddress = regexp.MustCompile(`(正在尝试连接 SSH 服务器 |无法连接 SSH 服务器 |已建立 TCP 连接 |正在请求远端监听 |，转发至本机 |SSH 服务器拒绝远端监听请求 |远端监听请求未完成 |服务器已接受远端监听请求 |远端监听 )[^ （，。]+`)

func copyRedactedEvents(destination io.Writer, source io.Reader) error {
	reader := bufio.NewReader(source)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) != 0 {
			if _, writeErr := destination.Write(redactEventAddresses(line)); writeErr != nil {
				return writeErr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func redactEventAddresses(line []byte) []byte {
	var fields map[string]json.RawMessage
	var message string
	if !loggedAddress.Match(line) || json.Unmarshal(line, &fields) != nil || json.Unmarshal(fields["message"], &message) != nil {
		return line
	}
	redacted := loggedAddress.ReplaceAllStringFunc(message, func(match string) string {
		split := strings.LastIndexByte(match, ' ') + 1
		host, port, err := net.SplitHostPort(match[split:])
		if err != nil {
			return match
		}
		return match[:split] + net.JoinHostPort(MaskAddress(host), port)
	})
	if redacted == message {
		return line
	}
	fields["message"], _ = json.Marshal(redacted)
	encoded, _ := json.Marshal(fields)
	return append(encoded, '\n')
}
