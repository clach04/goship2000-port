package configuration

import "encoding/json"

type AudioEdition string

const (
	EditionPC    AudioEdition = "pc"
	EditionAmiga AudioEdition = "amiga"
)

func (e AudioEdition) EffectivePreference() AudioEdition {
	if e == EditionAmiga {
		return e
	}
	return EditionPC
}

// Recover each optional preference independently, including from old or malformed values.
func (e *AudioEdition) UnmarshalJSON(b []byte) error {
	var value string
	_ = json.Unmarshal(b, &value)
	*e = AudioEdition(value).EffectivePreference()
	return nil
}

type AudioEditions struct {
	Music   AudioEdition `json:"music_edition"`
	Effects AudioEdition `json:"effects_edition"`
	Speech  AudioEdition `json:"speech_edition"`
	Rotor   AudioEdition `json:"rotor_edition"`
}

func UniformEditions(e AudioEdition) AudioEditions {
	return AudioEditions{Music: e, Effects: e, Speech: e, Rotor: e}
}

func (e AudioEditions) Preset() string {
	m := e.Music.EffectivePreference()
	if m == e.Effects.EffectivePreference() && m == e.Speech.EffectivePreference() && m == e.Rotor.EffectivePreference() {
		return string(m)
	}
	return "custom"
}
