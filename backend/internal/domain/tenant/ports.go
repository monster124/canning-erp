package tenant

// PasswordEncryptor — шифрование секретов тенанта (DSN-пароли).
// Реализация: infrastructure/security.AESGCMEncryptor.
// Живёт в domain, чтобы application и infrastructure зависели
// от порта, а не друг от друга (иначе цикл).
type PasswordEncryptor interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

// PasswordHasher — хеширование паролей пользователей (argon2id).
// Реализация: infrastructure/security.Argon2Hasher.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) (bool, error)
}