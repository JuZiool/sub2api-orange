package service

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Orange 特有：异常终止不重试，已生成的图片仍须与正常出口使用相同的计量规则。
func TestOrangeChatInterruptedImageOutputs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const completed = `data: {"type":"response.output_item.done","output_index":0,"item":{"type":"image_generation_call","id":"img_1","status":"completed","size":"1536x1024","result":"aW1n"}}

`
	const partial = `data: {"type":"response.output_item.done","output_index":1,"item":{"type":"image_generation_call","id":"img_2","status":"generating","size":"1024x1024","result":"cGFydA=="}}

`
	for _, status := range []string{"cancelled", "incomplete"} {
		terminal := fmt.Sprintf(`data: {"type":"response.%s","response":{"status":%q,"usage":{"input_tokens":7,"output_tokens":3}}}`, status, status) + "\n\n"
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", status, stream), func(t *testing.T) {
				rec, result, err := orangeForwardChatTerminal(t, stream, "hello", completed+completed+partial+terminal)
				require.ErrorAs(t, err, new(*orangeChatTerminalError))
				require.NotErrorAs(t, err, new(*UpstreamFailoverError))
				if !stream {
					require.Equal(t, http.StatusBadGateway, rec.Code)
				}
				require.NotNil(t, result)
				require.Equal(t, 3, result.Usage.OutputTokens)
				require.Equal(t, 1, result.ImageCount)
				require.Equal(t, []string{"1536x1024"}, result.ImageOutputSizes)
			})
		}
	}
}
