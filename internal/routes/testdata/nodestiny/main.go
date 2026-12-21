package main

type runner interface{ Run() }
type local struct{}

func (local) Run() {}
func main()        { var r runner = local{}; r.Run() }
