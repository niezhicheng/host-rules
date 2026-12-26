package request

// DatabaseSwitch 测试或切换控制面数据库。密码留空时沿用已保存的密码。
type DatabaseSwitch struct {
	DbType    string `json:"dbType"`
	Path      string `json:"path"`
	Port      string `json:"port"`
	DbName    string `json:"dbName"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Overwrite bool   `json:"overwrite"`
}
