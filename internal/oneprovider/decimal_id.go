// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"encoding/json"
	"errors"
)

// DecimalID preserves the exact digits of an API identifier whether OneCloud
// sends a JSON integer or the string form shown in the API reference.
type DecimalID string

func (id *DecimalID) UnmarshalJSON(raw []byte) error {
	value := string(raw)
	if len(raw) != 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return errors.New("invalid decimal identifier")
		}
	}
	if !decimalPattern.MatchString(value) {
		return errors.New("invalid decimal identifier")
	}
	*id = DecimalID(value)
	return nil
}
