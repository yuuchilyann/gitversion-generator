package llm

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	PostURL           string `json:"post_url"`
	Model             string `json:"model"`
	APIKey            string `json:"api_key"`
	RequestTimeoutSec int    `json:"request_timeout_sec"`
}

func (c Config) IsComplete() bool {
	return strings.TrimSpace(c.PostURL) != "" && strings.TrimSpace(c.Model) != ""
}

func DefaultConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "gitversion-generator", "config.json"), nil
}

func LoadOrPromptConfig(path string, in io.Reader, out io.Writer) (Config, error) {
	cfg, err := LoadConfig(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}

	if cfg.IsComplete() {
		return cfg, nil
	}

	reader := bufio.NewReader(in)
	fmt.Fprintln(out, "請輸入 LLM API 端點 URL（建議使用 Chat Completions 端點）")
	fmt.Fprintln(out, "範例:")
	fmt.Fprintln(out, "OpenAI API: https://api.openai.com/v1/chat/completions")
	fmt.Fprintln(out, "本機LLM服務: http://localhost:12345/v1/chat/completions")
	cfg.PostURL, err = promptValue(reader, out, "LLM API 端點 URL", cfg.PostURL, false)
	if err != nil {
		return Config{}, err
	}
	cfg.Model, err = promptValue(reader, out, "請輸入 LLM model", cfg.Model, false)
	if err != nil {
		return Config{}, err
	}
	cfg.APIKey, err = promptValue(reader, out, "請輸入 API key（可留空）", cfg.APIKey, true)
	if err != nil {
		return Config{}, err
	}
	timeoutDefault := "120"
	if cfg.RequestTimeoutSec > 0 {
		timeoutDefault = strconv.Itoa(cfg.RequestTimeoutSec)
	}
	timeoutText, err := promptValue(reader, out, "請輸入 LLM 逾時秒數（預設 120）", timeoutDefault, false)
	if err != nil {
		return Config{}, err
	}
	timeoutSec, err := strconv.Atoi(strings.TrimSpace(timeoutText))
	if err != nil || timeoutSec <= 0 {
		timeoutSec = 120
	}
	cfg.RequestTimeoutSec = timeoutSec

	save, err := promptYesNo(reader, out, "是否儲存設定供下次使用？(y/N): ")
	if err != nil {
		return Config{}, err
	}
	if save {
		if err := SaveConfig(path, cfg); err != nil {
			return Config{}, err
		}
		fmt.Fprintf(out, "設定已儲存: %s\n", path)
	}

	return cfg, nil
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.RequestTimeoutSec <= 0 {
		cfg.RequestTimeoutSec = 120
	}
	return cfg, nil
}

func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func promptValue(reader *bufio.Reader, out io.Writer, label, defaultValue string, allowEmpty bool) (string, error) {
	for {
		if strings.TrimSpace(defaultValue) != "" {
			fmt.Fprintf(out, "%s [%s]: ", label, defaultValue)
		} else {
			fmt.Fprintf(out, "%s: ", label)
		}

		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		value := strings.TrimSpace(line)
		if value == "" {
			value = strings.TrimSpace(defaultValue)
		}

		if value == "" && !allowEmpty {
			fmt.Fprintln(out, "此欄位不可為空，請重新輸入。")
			if errors.Is(err, io.EOF) {
				return "", io.EOF
			}
			continue
		}
		return value, nil
	}
}

func promptYesNo(reader *bufio.Reader, out io.Writer, label string) (bool, error) {
	fmt.Fprint(out, label)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	value := strings.ToLower(strings.TrimSpace(line))
	return value == "y" || value == "yes", nil
}
