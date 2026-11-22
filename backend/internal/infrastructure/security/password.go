package security

// Password.go оставлен как тонкий реэкспорт, чтобы старые импорты
// NewArgon2Hasher из этого файла не ломались. Реализация — argon2.go.

func NewPasswordHasher() *Argon2Hasher {
	return NewArgon2Hasher()
}
