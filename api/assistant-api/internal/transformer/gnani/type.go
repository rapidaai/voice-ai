package gnani

type sttMessage struct {
	Type     string   `json:"type"`
	Text     string   `json:"text"`
	Message  string   `json:"message"`
	Language string   `json:"detected_language_code"`
	Latency  *float64 `json:"latency"`
}
