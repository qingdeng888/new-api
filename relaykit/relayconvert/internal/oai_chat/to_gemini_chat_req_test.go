package oaichat

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	relaymedia "github.com/QuantumNous/new-api/relaykit/relayconvert/internal/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAIChatRequestToGeminiPreservesTextAroundMarkdownImages(t *testing.T) {
	relaymedia.SetMediaResolver(relaymedia.MediaResolver{
		DecodeBase64FileData: func(string) (string, string, error) {
			return "image/png", "aGVsbG8=", nil
		},
	})
	t.Cleanup(func() { relaymedia.SetMediaResolver(relaymedia.MediaResolver{}) })

	const image = "![image](data:image/png;base64,aGVsbG8=)"
	imagePart := dto.GeminiPart{
		InlineData: &dto.GeminiInlineData{MimeType: "image/png", Data: "aGVsbG8="},
	}
	tests := []struct {
		name    string
		content string
		want    []dto.GeminiPart
	}{
		{
			name:    "plain text",
			content: "Describe the picture",
			want:    []dto.GeminiPart{{Text: "Describe the picture"}},
		},
		{
			name:    "text before and after the image",
			content: "before " + image + " after",
			want:    []dto.GeminiPart{{Text: "before "}, imagePart, {Text: " after"}},
		},
		{
			name:    "instructions after a leading image",
			content: image + " Describe this image",
			want:    []dto.GeminiPart{imagePart, {Text: " Describe this image"}},
		},
		{
			name:    "multiple images with text between and after",
			content: image + " compared with " + image + " explain the differences",
			want:    []dto.GeminiPart{imagePart, {Text: " compared with "}, imagePart, {Text: " explain the differences"}},
		},
		{
			name:    "image at the end adds no empty text part",
			content: "Describe " + image,
			want:    []dto.GeminiPart{{Text: "Describe "}, imagePart},
		},
		{
			name:    "incomplete image syntax after an image is preserved as text",
			content: image + " then ![unfinished",
			want:    []dto.GeminiPart{imagePart, {Text: " then ![unfinished"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := OpenAIChatRequestToGeminiGenerateContent(context.Background(), dto.GeneralOpenAIRequest{
				Model:    "gemini-2.5-flash",
				Messages: []dto.Message{{Role: "user", Content: tt.content}},
			}, nil)
			require.NoError(t, err)
			require.Len(t, got.Contents, 1)
			assert.Equal(t, tt.want, got.Contents[0].Parts)
		})
	}
}
