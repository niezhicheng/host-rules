package response

// DatabaseEndpoint 一种数据库的连接参数。密码不返回。
type DatabaseEndpoint struct {
	Path        string `json:"path"`
	Port        string `json:"port,omitempty"`
	DbName      string `json:"dbName"`
	Username    string `json:"username,omitempty"`
	PasswordSet bool   `json:"passwordSet"`
}

// DatabaseSettings 当前生效的数据库，以及三种数据库各自保存的连接参数。
type DatabaseSettings struct {
	DbType string           `json:"dbType"`
	Sqlite DatabaseEndpoint `json:"sqlite"`
	Mysql  DatabaseEndpoint `json:"mysql"`
	Pgsql  DatabaseEndpoint `json:"pgsql"`
}

// DatabaseSwitch 切换完成后控制面即将重启。
type DatabaseSwitch struct {
	Restarting bool `json:"restarting"`
}
