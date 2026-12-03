package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"auto-khong-che/internal/model"
)

const (
	accountsFileName = "accounts.json"
	settingsFileName = "settings.json"
	serversFileName  = "servers.json"
	vaultKeyFileName = ".vault.key"
)

// Store quản lý lưu trữ cấu hình, danh sách acc (mã hóa AES-GCM password), và server.
type Store struct {
	mu       sync.RWMutex
	dataDir  string
	vaultKey []byte
	accounts []model.Account
	settings model.Settings
	servers  []model.ServerConfig
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("tạo thư mục data: %w", err)
	}
	key, err := loadOrCreateVaultKey(filepath.Join(dataDir, vaultKeyFileName))
	if err != nil {
		return nil, err
	}
	s := &Store{
		dataDir:  dataDir,
		vaultKey: key,
		settings: model.DefaultSettings(),
		servers:  DefaultServers(),
	}
	if err := s.loadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) loadAll() error {
	// Settings
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, settingsFileName)); err == nil {
		var cfg model.Settings
		if json.Unmarshal(raw, &cfg) == nil {
			cfg.Normalize()
			s.settings = cfg
		}
	} else if os.IsNotExist(err) {
		_ = writeJSONAtomic(filepath.Join(s.dataDir, settingsFileName), s.settings)
	}

	// Servers
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, serversFileName)); err == nil {
		var srvs []model.ServerConfig
		if json.Unmarshal(raw, &srvs) == nil && len(srvs) > 0 {
			s.servers = srvs
		}
	} else if os.IsNotExist(err) {
		_ = writeJSONAtomic(filepath.Join(s.dataDir, serversFileName), s.servers)
	}

	// Accounts
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, accountsFileName)); err == nil {
		var accs []model.Account
		if err := json.Unmarshal(raw, &accs); err != nil {
			return fmt.Errorf("đọc accounts.json lỗi: %w", err)
		}
		for i := range accs {
			accs[i].Normalize()
			if accs[i].PasswordEnc != "" && accs[i].Password == "" {
				if plain, derr := decryptString(s.vaultKey, accs[i].PasswordEnc); derr == nil {
					accs[i].Password = plain
				}
			}
		}
		s.accounts = accs
	} else if os.IsNotExist(err) {
		s.accounts = []model.Account{}
		_ = s.persistAccountsLocked()
	}
	return nil
}

func (s *Store) ListAccounts() []model.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Account, len(s.accounts))
	for i, a := range s.accounts {
		cp := a
		cp.Auto = a.Auto.Clone()
		out[i] = cp
	}
	return out
}

func (s *Store) GetAccount(id int) (model.Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.accounts {
		if a.ID == id {
			cp := a
			cp.Auto = a.Auto.Clone()
			return cp, true
		}
	}
	return model.Account{}, false
}

func (s *Store) UpsertAccount(acc model.Account) (model.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc.Normalize()
	if acc.Username == "" {
		return model.Account{}, errors.New("tên tài khoản không được để trống")
	}
	if acc.ID <= 0 {
		nextID := 1
		for _, a := range s.accounts {
			if a.ID >= nextID {
				nextID = a.ID + 1
			}
		}
		acc.ID = nextID
		acc.WindowVisible = true
		s.accounts = append(s.accounts, acc)
	} else {
		found := false
		for i := range s.accounts {
			if s.accounts[i].ID == acc.ID {
				if acc.Password == "" {
					acc.Password = s.accounts[i].Password
				}
				s.accounts[i] = acc
				found = true
				break
			}
		}
		if !found {
			s.accounts = append(s.accounts, acc)
		}
	}
	if err := s.persistAccountsLocked(); err != nil {
		return model.Account{}, err
	}
	cp := acc
	cp.Auto = acc.Auto.Clone()
	return cp, nil
}

func (s *Store) MutateAccount(id int, fn func(*model.Account)) (model.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.accounts {
		if s.accounts[i].ID == id {
			fn(&s.accounts[i])
			s.accounts[i].Normalize()
			if err := s.persistAccountsLocked(); err != nil {
				return model.Account{}, true, err
			}
			cp := s.accounts[i]
			cp.Auto = cp.Auto.Clone()
			return cp, true, nil
		}
	}
	return model.Account{}, false, nil
}

func (s *Store) DeleteAccounts(ids []int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	del := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		del[id] = struct{}{}
	}
	kept := make([]model.Account, 0, len(s.accounts))
	removed := 0
	for _, a := range s.accounts {
		if _, ok := del[a.ID]; ok {
			removed++
			continue
		}
		kept = append(kept, a)
	}
	if removed == 0 {
		return 0, nil
	}
	s.accounts = kept
	return removed, s.persistAccountsLocked()
}

func (s *Store) GetSettings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.settings
	cp.SharedPinnedTargets = append([]model.TargetPin(nil), s.settings.SharedPinnedTargets...)
	return cp
}

func (s *Store) SaveSettings(cfg model.Settings) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg.Normalize()
	s.settings = cfg
	if err := writeJSONAtomic(filepath.Join(s.dataDir, settingsFileName), s.settings); err != nil {
		return model.Settings{}, err
	}
	cp := s.settings
	cp.SharedPinnedTargets = append([]model.TargetPin(nil), s.settings.SharedPinnedTargets...)
	return cp, nil
}

func (s *Store) MutateSettings(fn func(*model.Settings)) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.settings)
	s.settings.Normalize()
	if err := writeJSONAtomic(filepath.Join(s.dataDir, settingsFileName), s.settings); err != nil {
		return model.Settings{}, err
	}
	cp := s.settings
	cp.SharedPinnedTargets = append([]model.TargetPin(nil), s.settings.SharedPinnedTargets...)
	return cp, nil
}

func (s *Store) ListServers() []model.ServerConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.ServerConfig, len(s.servers))
	copy(out, s.servers)
	return out
}

func (s *Store) SaveServers(srvs []model.ServerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(srvs) == 0 {
		return errors.New("danh sách server không được rỗng")
	}
	s.servers = append([]model.ServerConfig(nil), srvs...)
	return writeJSONAtomic(filepath.Join(s.dataDir, serversFileName), s.servers)
}

func (s *Store) FindServer(id int) (model.ServerConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, srv := range s.servers {
		if srv.ID == id {
			return srv, true
		}
	}
	return model.ServerConfig{}, false
}

func (s *Store) persistAccountsLocked() error {
	disk := make([]model.Account, len(s.accounts))
	for i, a := range s.accounts {
		cp := a
		cp.Auto = a.Auto.Clone()
		if cp.Password != "" {
			enc, err := encryptString(s.vaultKey, cp.Password)
			if err != nil {
				return err
			}
			cp.PasswordEnc = enc
			cp.Password = ""
		}
		disk[i] = cp
	}
	return writeJSONAtomic(filepath.Join(s.dataDir, accountsFileName), disk)
}

func loadOrCreateVaultKey(path string) ([]byte, error) {
	if raw, err := os.ReadFile(path); err == nil {
		if key, decErr := base64.StdEncoding.DecodeString(string(raw)); decErr == nil && len(key) == 32 {
			return key, nil
		}
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("sinh vault key: %w", err)
	}
	enc := base64.StdEncoding.EncodeToString(key)
	if err := os.WriteFile(path, []byte(enc), 0o600); err != nil {
		return nil, fmt.Errorf("ghi vault key: %w", err)
	}
	return key, nil
}

func encryptString(key []byte, plain string) (string, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func decryptString(key []byte, enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext quá ngắn")
	}
	pt, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func writeJSONAtomic(dst string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, wErr := f.Write(data)
	cErr := f.Close()
	if wErr != nil || cErr != nil {
		_ = os.Remove(tmp)
		if wErr != nil {
			return wErr
		}
		return cErr
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		if err2 := os.Rename(tmp, dst); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

// DefaultServers danh sách 22 server NRO chuẩn (đồng bộ với dàn tool ModX).
func DefaultServers() []model.ServerConfig {
	return []model.ServerConfig{
		{ID: 0, Name: "Vũ trụ 1", Host: "dragon1.teamobi.com", Port: 14445},
		{ID: 1, Name: "Vũ trụ 2", Host: "dragon2.teamobi.com", Port: 14445},
		{ID: 2, Name: "Vũ trụ 3", Host: "dragon3.teamobi.com", Port: 14445},
		{ID: 3, Name: "Vũ trụ 4", Host: "dragon4.teamobi.com", Port: 14445},
		{ID: 4, Name: "Vũ trụ 5", Host: "dragon5.teamobi.com", Port: 14445},
		{ID: 5, Name: "Vũ trụ 6", Host: "dragon6.teamobi.com", Port: 14445},
		{ID: 6, Name: "Vũ trụ 7", Host: "dragon7.teamobi.com", Port: 14445},
		{ID: 7, Name: "Vũ trụ 8", Host: "dragon10.teamobi.com", Port: 14446},
		{ID: 8, Name: "Vũ trụ 9", Host: "dragon10.teamobi.com", Port: 14447},
		{ID: 9, Name: "Vũ trụ 10", Host: "dragon10.teamobi.com", Port: 14445},
		{ID: 10, Name: "Vũ trụ 11", Host: "dragon11.teamobi.com", Port: 14445},
		{ID: 11, Name: "Vũ trụ 12", Host: "dragon12.teamobi.com", Port: 14445},
		{ID: 12, Name: "Võ đài liên vũ trụ", Host: "dragon6.teamobi.com", Port: 20000},
		{ID: 13, Name: "Universe 1", Host: "dragon.indonaga.com", Port: 14445},
		{ID: 14, Name: "Naga", Host: "dragon.indonaga.com", Port: 14446},
		{ID: 15, Name: "Super 1", Host: "dragon11.teamobi.com", Port: 14446},
		{ID: 16, Name: "Super 2", Host: "dragonsuper.teamobi.com", Port: 17001},
		{ID: 17, Name: "Vũ trụ 13", Host: "dragon13.teamobi.com", Port: 14446},
		{ID: 18, Name: "VIP 2", Host: "dragon11.teamobi.com", Port: 18001},
		{ID: 19, Name: "Vũ trụ 14", Host: "dragon14.teamobi.com", Port: 18001},
		{ID: 20, Name: "Vũ trụ 15", Host: "dragon15.teamobi.com", Port: 14445},
		{ID: 21, Name: "Super 3", Host: "dragonsuper3.teamobi.com", Port: 17001},
	}
}
