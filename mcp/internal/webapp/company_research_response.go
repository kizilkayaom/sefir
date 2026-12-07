package webapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCompanyResearchResponseBytes = 1024 * 1024

var (
	errCompanyResearchProviderUnavailable = errors.New("The selected AI provider is not configured")
	errCompanyResearchInvalidResponse     = errors.New("Agent returned invalid company research")
	companyResearchQuotedLocalPattern     = regexp.MustCompile(`"(?:\\.|[^"\\])*"\s*@`)
)

type companyResearchSuggestion struct {
	Field    string `json:"field"`
	Value    string `json:"value"`
	Evidence string `json:"evidence"`
}

func parseCompanyResearchSuggestions(response json.RawMessage, pageText string) ([]companyResearchSuggestion, error) {
	if len(response) > maxCompanyResearchResponseBytes || !utf8.Valid(response) {
		return nil, errCompanyResearchInvalidResponse
	}
	object, err := decodeCompanyResearchObject(response)
	if err != nil || len(object) != 1 {
		return nil, errCompanyResearchInvalidResponse
	}
	if rawError, ok := object["error"]; ok {
		var code string
		if json.Unmarshal(rawError, &code) == nil && code == "provider_unavailable" {
			return nil, errCompanyResearchProviderUnavailable
		}
		return nil, errCompanyResearchInvalidResponse
	}
	var findings []json.RawMessage
	if json.Unmarshal(object["findings"], &findings) != nil || findings == nil || len(findings) > 20 {
		return nil, errCompanyResearchInvalidResponse
	}
	suggestions := make([]companyResearchSuggestion, 0, len(findings))
	for _, raw := range findings {
		fields, err := decodeCompanyResearchObject(raw)
		if err != nil || len(fields) != 3 || fields["field"] == nil || fields["value"] == nil || fields["evidence"] == nil {
			return nil, errCompanyResearchInvalidResponse
		}
		var finding companyResearchSuggestion
		if json.Unmarshal(raw, &finding) != nil || !validCompanyResearchFinding(finding, pageText) {
			return nil, errCompanyResearchInvalidResponse
		}
		suggestions = append(suggestions, finding)
	}
	return suggestions, nil
}

func decodeCompanyResearchObject(raw json.RawMessage) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errCompanyResearchInvalidResponse
	}
	object := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, errCompanyResearchInvalidResponse
		}
		key, ok := token.(string)
		if !ok {
			return nil, errCompanyResearchInvalidResponse
		}
		if _, exists := object[key]; exists {
			return nil, errCompanyResearchInvalidResponse
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, errCompanyResearchInvalidResponse
		}
		object[key] = value
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return nil, errCompanyResearchInvalidResponse
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errCompanyResearchInvalidResponse
	}
	return object, nil
}

func validCompanyResearchFinding(finding companyResearchSuggestion, pageText string) bool {
	for _, value := range []string{finding.Value, finding.Evidence} {
		if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || strings.ContainsRune(value, '\x00') {
			return false
		}
	}
	if utf8.RuneCountInString(finding.Value) > 1000 || utf8.RuneCountInString(finding.Evidence) > 500 ||
		!strings.Contains(pageText, finding.Evidence) {
		return false
	}
	switch finding.Field {
	case "sector":
		return utf8.RuneCountInString(finding.Value) <= 200
	case "product", "summary":
		return true
	case "contact_email":
		return validEmail(finding.Value) &&
			containsCompleteCompanyEmail(finding.Evidence, finding.Value) &&
			containsCompleteCompanyEmail(pageText, finding.Value)
	default:
		return false
	}
}

func containsCompleteCompanyEmail(text, address string) bool {
	if address == "" {
		return false
	}
	quotedLocals := companyResearchQuotedLocalPattern.FindAllStringIndex(text, -1)
	quoted := 0
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], address)
		if index == -1 {
			return false
		}
		start := offset + index
		offset = start + 1
		for quoted < len(quotedLocals) && quotedLocals[quoted][1] <= start {
			quoted++
		}
		if quoted < len(quotedLocals) && quotedLocals[quoted][0] < start && start < quotedLocals[quoted][1] {
			continue
		}
		if start > 0 {
			before, _ := utf8.DecodeLastRuneInString(text[:start])
			if !unicode.IsSpace(before) && !strings.ContainsRune(`<>()[]{},;:"`, before) {
				continue
			}
		}
		end := start + len(address)
		for end < len(text) && strings.ContainsRune(".!?", rune(text[end])) {
			end++
		}
		if end < len(text) {
			after, _ := utf8.DecodeRuneInString(text[end:])
			if !unicode.IsSpace(after) && !strings.ContainsRune(`<>()[]{},;:"`, after) {
				continue
			}
		}
		return true
	}
	return false
}
