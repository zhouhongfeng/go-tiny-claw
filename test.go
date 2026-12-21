package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	input := "/hello.txt"
	workDir, _ := os.Getwd()
	fullPath := filepath.Join(workDir, input)
	fmt.Println(fullPath)

	file, err := os.Open(fullPath)
	if err != nil {
		fmt.Printf("打开文件失败: %v", err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		fmt.Printf("读取文件内容失败: %v", err)
	}
	fmt.Println(string(content))
}
