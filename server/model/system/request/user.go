package request

type Login struct {
	Username string `json:"username" binding:"required,max=80"`
	Password string `json:"password" binding:"required,max=512"`
}
