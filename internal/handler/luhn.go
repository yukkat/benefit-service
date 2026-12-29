package handler

// isValidOrderNumber проверяет, что номер состоит только из цифр
// и проходит проверку по алгоритму Луна.
func isValidOrderNumber(number string) bool {
	if number == "" {
		return false
	}

	sum := 0
	// Идём по цифрам справа налево и удваиваем каждую вторую.
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		ch := number[i]
		if ch < '0' || ch > '9' {
			return false
		}

		digit := int(ch - '0')
		if double {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}

		sum += digit
		double = !double
	}

	return sum%10 == 0
}
