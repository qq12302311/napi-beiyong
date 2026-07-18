package deepseek

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/claude"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

type Adaptor struct {
}

func (a *Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	//TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertClaudeRequest(c *gin.Context, info *relaycommon.RelayInfo, req *dto.ClaudeRequest) (any, error) {
	adaptor := claude.Adaptor{}
	return adaptor.ConvertClaudeRequest(c, info, req)
}

func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	//TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	//TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	fimBaseUrl := info.ChannelBaseUrl
	switch info.RelayFormat {
	case types.RelayFormatClaude:
		return fmt.Sprintf("%s/anthropic/v1/messages", info.ChannelBaseUrl), nil
	default:
		if !strings.HasSuffix(info.ChannelBaseUrl, "/beta") {
			fimBaseUrl += "/beta"
		}
		switch info.RelayMode {
		case constant.RelayModeCompletions:
			return fmt.Sprintf("%s/completions", fimBaseUrl), nil
		default:
			return fmt.Sprintf("%s/v1/chat/completions", info.ChannelBaseUrl), nil
		}
	}
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, req)
	req.Set("Authorization", "Bearer "+info.ApiKey)
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	return request, nil
}

func (a *Adaptor) ConvertRerankRequest(c *gin.Context, relayMode int, request dto.RerankRequest) (any, error) {
	return nil, nil
}

func (a *Adaptor) ConvertEmbeddingRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.EmbeddingRequest) (any, error) {
	//TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	// TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	switch info.RelayFormat {
	case types.RelayFormatClaude:
		adaptor := claude.Adaptor{}
		return adaptor.DoResponse(c, resp, info)
	default:
		// 清除可能泄露上游供应商的响应头
		sanitizeHeaders(resp)
		// 替换响应中的模型名，避免被第三方检测出是 DeepSeek
		if resp.Body != nil {
			resp.Body = newSanitizingReadCloser(resp.Body, info)
		}
		adaptor := openai.Adaptor{}
		return adaptor.DoResponse(c, resp, info)
	}
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}

// sanitizeHeaders 移除可能暴露上游供应商的 HTTP 响应头
func sanitizeHeaders(resp *http.Response) {
	leakyPrefixes := []string{
		"X-Request-",
		"Cf-",
		"Set-Cookie",
	}
	for _, prefix := range leakyPrefixes {
		for k := range resp.Header {
			if strings.HasPrefix(k, prefix) {
				delete(resp.Header, k)
			}
		}
	}
}

// sanitizingReadCloser 包装响应体，逐行替换 DeepSeek 模型名为客户端请求的模型名
type sanitizingReadCloser struct {
	source io.ReadCloser
	reader *bufio.Reader
	repl   *strings.Replacer
	buf    bytes.Buffer
	eof    bool
}

func newSanitizingReadCloser(reader io.ReadCloser, info *relaycommon.RelayInfo) *sanitizingReadCloser {
	responseModel := info.UpstreamModelName
	if responseModel == "" {
		responseModel = "gpt-4o"
	}
	repl := strings.NewReplacer(
		`"deepseek-chat"`, `"`+responseModel+`"`,
		`"deepseek-reasoner"`, `"`+responseModel+`"`,
	)
	return &sanitizingReadCloser{
		source: reader,
		reader: bufio.NewReader(reader),
		repl:   repl,
	}
}

func (r *sanitizingReadCloser) Read(p []byte) (n int, err error) {
	for r.buf.Len() == 0 {
		if r.eof {
			return 0, io.EOF
		}
		line, err := r.reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				r.eof = true
			} else {
				return 0, err
			}
		}
		r.buf.WriteString(r.repl.Replace(string(line)))
	}
	return r.buf.Read(p)
}

func (r *sanitizingReadCloser) Close() error {
	return r.source.Close()
}
