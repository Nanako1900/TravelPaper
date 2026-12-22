package config

import "testing"

func TestStorageLimitDefaultsAndDecimalUnits(t *testing.T) {
	env := validEnv()
	cfg, err := load(env)
	if err != nil || cfg.UploadQuotas.Account != 50_000_000_000 || cfg.UploadQuotas.Site != 200_000_000_000 || cfg.StorageMinFree != 1_000_000_000 {
		t.Fatal("unexpected default upload limits")
	}
	env["STORAGE_ACCOUNT_QUOTA_GB"] = "3"
	env["STORAGE_SITE_QUOTA_GB"] = "7"
	env["STORAGE_MIN_FREE_MB"] = "15"
	cfg, err = load(env)
	if err != nil || cfg.UploadQuotas.Account != 3_000_000_000 || cfg.UploadQuotas.Site != 7_000_000_000 || cfg.StorageMinFree != 15_000_000 {
		t.Fatal("upload limits must use decimal GB and MB")
	}
}

func TestRejectInvalidStorageLimits(t *testing.T) {
	for _, key := range []string{"STORAGE_ACCOUNT_QUOTA_GB", "STORAGE_SITE_QUOTA_GB", "STORAGE_MIN_FREE_MB"} {
		for _, value := range []string{"-1", "0", "+1", "01", "1.2", "1 MB", "99999999999999999999"} {
			env := validEnv()
			env[key] = value
			if _, err := load(env); err == nil || err.Error() != key+" is outside the supported range" {
				t.Errorf("%s=%q: got %v, want invalid limit", key, value, err)
			}
		}
	}
}
