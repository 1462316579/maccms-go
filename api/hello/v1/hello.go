package v1

import "github.com/gogf/gf/v2/frame/g"

type HelloReq struct {
	g.Meta `path:"/hello" tags:"Hello" method:"GET"`
	Name   string `json:"name"`
}

type HelloRes struct {
	Content string `json:"content"`
}
