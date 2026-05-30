package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const dataFile = "articles.json"

const (
	StatusPending       = "pending"
	StatusApproved      = "approved"
	StatusRejected      = "rejected"
	StatusNeedsRevision = "needs-revision"
)

var validStatuses = map[string]bool{
	StatusPending:       true,
	StatusApproved:      true,
	StatusRejected:      true,
	StatusNeedsRevision: true,
}

type ReviewRecord struct {
	Reviewer   string    `json:"reviewer"`
	Score      int       `json:"score"`
	Status     string    `json:"status"`
	Comment    string    `json:"comment"`
	ReviewedAt time.Time `json:"reviewed_at"`
}

type Article struct {
	ID             int            `json:"id"`
	Title          string         `json:"title"`
	Author         string         `json:"author"`
	Category       string         `json:"category"`
	URL            string         `json:"url"`
	CreatedAt      time.Time      `json:"created_at"`
	Status         string         `json:"status"`
	ReviewHistory  []ReviewRecord `json:"review_history,omitempty"`
}

func loadArticles() ([]Article, error) {
	data, err := os.ReadFile(dataFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []Article{}, nil
		}
		return nil, err
	}
	var articles []Article
	if len(data) == 0 {
		return []Article{}, nil
	}
	err = json.Unmarshal(data, &articles)
	return articles, err
}

func saveArticles(articles []Article) error {
	data, err := json.MarshalIndent(articles, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(dataFile, data, 0644)
}

func nextID(articles []Article) int {
	maxID := 0
	for _, a := range articles {
		if a.ID > maxID {
			maxID = a.ID
		}
	}
	return maxID + 1
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	title := fs.String("title", "", "文章标题")
	author := fs.String("author", "", "文章作者")
	category := fs.String("category", "", "文章分类")
	url := fs.String("url", "", "文章链接")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *title == "" || *author == "" || *category == "" || *url == "" {
		return fmt.Errorf("所有参数(--title, --author, --category, --url)都不能为空")
	}

	articles, err := loadArticles()
	if err != nil {
		return err
	}

	article := Article{
		ID:        nextID(articles),
		Title:     *title,
		Author:    *author,
		Category:  *category,
		URL:       *url,
		CreatedAt: time.Now(),
		Status:    StatusPending,
	}

	articles = append(articles, article)
	if err := saveArticles(articles); err != nil {
		return err
	}

	fmt.Printf("文章录入成功，ID: %d\n", article.ID)
	return nil
}

func cmdReview(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("缺少文章ID参数")
	}

	idStr := args[0]
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return fmt.Errorf("ID必须是整数: %s", idStr)
	}

	fs := flag.NewFlagSet("review", flag.ExitOnError)
	reviewer := fs.String("reviewer", "", "审核人")
	score := fs.Int("score", 0, "质量评分(1-10)")
	status := fs.String("status", "", "审核状态: approved/rejected/needs-revision")
	comment := fs.String("comment", "", "审核意见")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	if *reviewer == "" || *status == "" {
		return fmt.Errorf("--reviewer 和 --status 参数不能为空")
	}

	statusLower := strings.ToLower(*status)
	if !validStatuses[statusLower] {
		return fmt.Errorf("无效的审核状态: %s，允许的值: pending/approved/rejected/needs-revision", *status)
	}

	if statusLower == StatusPending {
		return fmt.Errorf("review 命令不能设置为 pending 状态")
	}

	if *score < 1 || *score > 10 {
		return fmt.Errorf("评分必须在 1-10 之间")
	}

	articles, err := loadArticles()
	if err != nil {
		return err
	}

	found := false
	for i := range articles {
		if articles[i].ID == id {
			record := ReviewRecord{
				Reviewer:   *reviewer,
				Score:      *score,
				Status:     statusLower,
				Comment:    *comment,
				ReviewedAt: time.Now(),
			}
			articles[i].ReviewHistory = append(articles[i].ReviewHistory, record)
			articles[i].Status = statusLower
			found = true
			break
		}
	}

	if !found {
		return fmt.Errorf("未找到 ID 为 %d 的文章", id)
	}

	if err := saveArticles(articles); err != nil {
		return err
	}

	fmt.Printf("文章审核成功，ID: %d\n", id)
	return nil
}

func getLatestReview(a Article) (ReviewRecord, bool) {
	if len(a.ReviewHistory) == 0 {
		return ReviewRecord{}, false
	}
	return a.ReviewHistory[len(a.ReviewHistory)-1], true
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	status := fs.String("status", "", "按状态筛选")
	category := fs.String("category", "", "按分类筛选")
	if err := fs.Parse(args); err != nil {
		return err
	}

	articles, err := loadArticles()
	if err != nil {
		return err
	}

	var filtered []Article
	for _, a := range articles {
		if *status != "" && a.Status != *status {
			continue
		}
		if *category != "" && a.Category != *category {
			continue
		}
		filtered = append(filtered, a)
	}

	if len(filtered) == 0 {
		fmt.Println("没有符合条件的文章")
		return nil
	}

	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].ID < filtered[j].ID
	})

	fmt.Printf("%-4s %-30s %-10s %-12s %-15s %-10s\n", "ID", "标题", "作者", "分类", "状态", "评分")
	fmt.Println(strings.Repeat("-", 85))
	for _, a := range filtered {
		score := 0
		if latest, ok := getLatestReview(a); ok {
			score = latest.Score
		}
		fmt.Printf("%-4d %-30s %-10s %-12s %-15s %-10d\n",
			a.ID, truncate(a.Title, 30), truncate(a.Author, 10),
			truncate(a.Category, 12), a.Status, score)
	}
	return nil
}

func cmdStats(args []string) error {
	articles, err := loadArticles()
	if err != nil {
		return err
	}

	if len(articles) == 0 {
		fmt.Println("暂无文章数据")
		return nil
	}

	statusCount := make(map[string]int)
	categoryCount := make(map[string]int)
	totalScore := 0
	scoredCount := 0

	for _, a := range articles {
		statusCount[a.Status]++
		categoryCount[a.Category]++
		if latest, ok := getLatestReview(a); ok {
			totalScore += latest.Score
			scoredCount++
		}
	}

	fmt.Println("=== 统计信息 ===")
	fmt.Printf("文章总数: %d\n\n", len(articles))

	fmt.Println("各状态数量:")
	for _, s := range []string{StatusPending, StatusApproved, StatusRejected, StatusNeedsRevision} {
		fmt.Printf("  %-15s: %d\n", s, statusCount[s])
	}

	if scoredCount > 0 {
		avgScore := float64(totalScore) / float64(scoredCount)
		fmt.Printf("\n平均评分: %.2f (已评分: %d 篇)\n", avgScore, scoredCount)
	} else {
		fmt.Println("\n平均评分: 暂无评分数据")
	}

	fmt.Println("\n各分类文章数:")
	for cat, count := range categoryCount {
		fmt.Printf("  %-15s: %d\n", cat, count)
	}

	return nil
}

func cmdPending(args []string) error {
	articles, err := loadArticles()
	if err != nil {
		return err
	}

	var pendingArticles []Article
	for _, a := range articles {
		if a.Status == StatusPending {
			pendingArticles = append(pendingArticles, a)
		}
	}

	if len(pendingArticles) == 0 {
		fmt.Println("没有待审核的文章")
		return nil
	}

	sort.Slice(pendingArticles, func(i, j int) bool {
		return pendingArticles[i].CreatedAt.Before(pendingArticles[j].CreatedAt)
	})

	now := time.Now()
	fmt.Printf("%-4s %-30s %-10s %-12s %-20s %-10s\n",
		"ID", "标题", "作者", "分类", "创建时间", "紧急度")
	fmt.Println(strings.Repeat("-", 95))
	for _, a := range pendingArticles {
		days := int(now.Sub(a.CreatedAt).Hours() / 24)
		urgent := ""
		if days > 7 {
			urgent = "紧急"
		}
		fmt.Printf("%-4d %-30s %-10s %-12s %-20s %-10s\n",
			a.ID, truncate(a.Title, 30), truncate(a.Author, 10),
			truncate(a.Category, 12), a.CreatedAt.Format("2006-01-02 15:04:05"), urgent)
	}

	return nil
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-3]) + "..."
}

func printUsage() {
	fmt.Println("知识库文章管理工具")
	fmt.Println()
	fmt.Println("用法:")
	fmt.Println("  go run main.go <command> [arguments]")
	fmt.Println()
	fmt.Println("命令:")
	fmt.Println("  add       录入文章")
	fmt.Println("  review    审核文章")
	fmt.Println("  list      筛选查看文章")
	fmt.Println("  stats     统计信息")
	fmt.Println("  pending   待审核文章列表")
	fmt.Println()
	fmt.Println("示例:")
	fmt.Println("  go run main.go add --title 'Go并发最佳实践' --author '张工' --category 技术 --url 'http://wiki/...'")
	fmt.Println("  go run main.go review 1 --reviewer '李工' --score 8 --status approved --comment '写得很好'")
	fmt.Println("  go run main.go list --status approved --category 技术")
	fmt.Println("  go run main.go stats")
	fmt.Println("  go run main.go pending")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	var err error
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "add":
		err = cmdAdd(args)
	case "review":
		err = cmdReview(args)
	case "list":
		err = cmdList(args)
	case "stats":
		err = cmdStats(args)
	case "pending":
		err = cmdPending(args)
	default:
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}
