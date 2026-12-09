package gnani

type timbreRequest struct {
	Text        string            `json:"text"`
	Model       string            `json:"model"`
	Voice       string            `json:"voice"`
	Language    string            `json:"language"`
	AudioConfig timbreAudioConfig `json:"audio_config"`
}

type timbreAudioConfig struct {
	Container  string `json:"container"`
	SampleRate int    `json:"sample_rate"`
}

type timbreChunk struct {
	Audio []byte `json:"audio"`
	Final bool   `json:"is_final"`
}
