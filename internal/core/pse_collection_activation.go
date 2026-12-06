package core

import "encoding/json"

// CollectionDisabled keeps legacy Remix activation compatible with upstream
// documents: an omitted enabled field means active, explicit false stays off.
// Encoding only the field also preserves siblings of embedded CollectionSpec.
type CollectionDisabled bool

func (d *CollectionDisabled) UnmarshalJSON(data []byte) error {
	var enabled *bool
	if err := json.Unmarshal(data, &enabled); err != nil {
		return err
	}
	*d = CollectionDisabled(enabled != nil && !*enabled)
	return nil
}

func (d CollectionDisabled) MarshalJSON() ([]byte, error) {
	return json.Marshal(!bool(d))
}
