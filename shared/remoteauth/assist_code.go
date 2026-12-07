package remoteauth

import (
	"crypto/rand"
	"fmt"
	"io"
	"strings"
)

const (
	// AssistCodeDigits is the number of digits in a temporary assistance code.
	AssistCodeDigits = 9
	// AssistLANPinDigits is the fallback PIN length for LAN-only assistance.
	AssistLANPinDigits = 6
)

// NormalizeAssistCode removes display separators and validates exactly nine digits.
func NormalizeAssistCode(value string) (string, error) {
	value = strings.TrimSpace(value)
	var digits strings.Builder
	for _, character := range value {
		switch {
		case character >= '0' && character <= '9':
			digits.WriteRune(character)
		case character == '-' || character == ' ' || character == '\t':
			continue
		default:
			return "", fmt.Errorf("%w: assistance code contains invalid characters", ErrAssistCodeInvalid)
		}
	}
	normalized := digits.String()
	if len(normalized) != AssistCodeDigits {
		return "", fmt.Errorf("%w: assistance code must have nine digits", ErrAssistCodeInvalid)
	}
	return normalized, nil
}

// FormatAssistCode returns the display form "842-917-304".
func FormatAssistCode(value string) string {
	normalized, err := NormalizeAssistCode(value)
	if err != nil {
		return strings.TrimSpace(value)
	}
	return normalized[0:3] + "-" + normalized[3:6] + "-" + normalized[6:9]
}

// GenerateAssistCode returns a cryptographically random nine-digit code.
func GenerateAssistCode(reader io.Reader) (string, error) {
	if reader == nil {
		reader = rand.Reader
	}
	digits := make([]byte, AssistCodeDigits)
	for index := range digits {
		value, err := randomDigit(reader, index == 0)
		if err != nil {
			return "", err
		}
		digits[index] = '0' + value
	}
	return string(digits), nil
}

// GenerateAssistLANPin returns a six-digit LAN-only fallback PIN.
func GenerateAssistLANPin(reader io.Reader) (string, error) {
	if reader == nil {
		reader = rand.Reader
	}
	digits := make([]byte, AssistLANPinDigits)
	for index := range digits {
		value, err := randomDigit(reader, index == 0)
		if err != nil {
			return "", err
		}
		digits[index] = '0' + value
	}
	return string(digits), nil
}

func randomDigit(reader io.Reader, nonzero bool) (byte, error) {
	var buffer [1]byte
	for attempts := 0; attempts < 64; attempts++ {
		if _, err := io.ReadFull(reader, buffer[:]); err != nil {
			return 0, err
		}
		if buffer[0] >= 250 {
			continue
		}
		value := buffer[0] % 10
		if nonzero && value == 0 {
			continue
		}
		return value, nil
	}
	return 0, fmt.Errorf("generate assistance code: entropy retry exhausted")
}
