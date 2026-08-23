# playclock

[![Go Reference](https://pkg.go.dev/badge/github.com/laconhub/playclock.svg)](https://pkg.go.dev/github.com/laconhub/playclock)
[![Go Report Card](https://goreportcard.com/badge/github.com/laconhub/playclock)](https://goreportcard.com/report/github.com/laconhub/playclock)
[![Tests](https://github.com/laconhub/playclock/actions/workflows/test.yml/badge.svg)](https://github.com/laconhub/playclock/actions/workflows/test.yml)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

**在服务端还原客户端此刻是否还在播放你推给它的音频。**

[English](README.md) | 简体中文

---

## 要解决的问题

一个流式下发合成语音的服务端，对每个分片只知道两件事：**什么时候发出去的**、**能播多久**。它看不到客户端的扬声器。

但很多判断都依赖「客户端现在还在说话吗」：

- 用户这句话是**打断**，还是数字人说完之后的正常接话？
- 如果是打断，落在这句话的**哪个位置**，好让数字人从那儿接着说？
- 下一句现在能发了吗？

而最直观的那个估算是**错的**：

```go
end := startedAt.Add(totalDuration)  // 错
```

音频是边生成边播的。只要某个分片的生成慢于前一个分片的播放时长，客户端就会**断粮**，直到下一个分片到达才恢复播放。这段静默不包含在任何分片的时长里——所以真实的播放终点被推后了，而且**每一次卡顿都会把后面的一切整体顺延，误差逐片累积**。

```
下发:      [A]----[B]------------[C]
           |      |              |
朴素估算:  |AAAA|BBBB|CCCC|            到这就结束了  ← 太早
实际:      |AAAA|  ..|BBBB|  ....|CCCC|  到这才结束
                  ↑          ↑
                 卡顿       卡顿        ← 没人算进去的静默
```

`playclock` 只用服务端真正掌握的那两个事实，把真实时间轴还原出来。

## 安装

```bash
go get github.com/laconhub/playclock
```

需要 Go 1.25 及以上。**零依赖。**

## 快速开始

```go
tl := playclock.New()

// 每次把分片交给客户端时
tl.Append(time.Now(), chunkDuration)

// 用户开口说话时
if st := tl.State(); st.IsPlaying {
    if st.Chunk != nil {
        log.Printf("在第 %d 个分片被打断，已播 %v，还剩 %v",
            st.Chunk.Index, st.Offset, st.Remaining)
    }
}

// 两句话之间
tl.Reset()
```

## 原理

游标逐片推进：

```go
cursor = max(cursor, chunk.SentAt) + chunk.Duration
```

取「前一片播完的时刻」和「本片到达的时刻」中**较晚的那个**，就把每次卡顿如实还原了出来，而不是当它不存在。整个思路就是这一个 `max`。

```go
tl := playclock.New(playclock.WithTailBuffer(0))
tl.Append(start, 100*time.Millisecond)                            // 播放 0..100ms
tl.Append(start.Add(300*time.Millisecond), 100*time.Millisecond)  // 迟到了

tl.EndsAt().Sub(start)  // 400ms，而不是朴素估算的 200ms
```

## 尾部缓冲

服务端观测不到最后一跳——网络传输，加上客户端自己的解码和播放缓冲，都夹在**分片发出**和**声音可闻**之间。

这段延迟从服务端无法测量。**但它的符号是确定的**：服务端的估算只会偏早，绝不会偏晚。所以尾部缓冲只向后延展。

```go
tl := playclock.New(playclock.WithTailBuffer(800 * time.Millisecond)) // 默认值
```

取舍很直接：

| 尾部缓冲 | 风险 |
| --- | --- |
| 太小 | 一句话的尾巴被当成已播完，而客户端其实还在念——这时候的打断会被**漏掉** |
| 太大 | 播放确实结束之后的正常说话被误判成**打断** |

客户端离得远、或者缓冲更激进的部署，应该把它调大。

### 「在播，但给不出位置」

落在尾部缓冲窗口内时，`playclock` 会报告播放仍在进行，**但拒绝给出位置**：

```go
st.IsPlaying     // true
st.HasPosition() // false —— st.Chunk 是 nil
```

这是刻意设计的，也是整个库最微妙的一处。越过还原出的播放终点之后，这句话大概率已经念完了，给位置就是猜。而把这个猜测交出去，等于诱导调用方**从一句已经说完的话中间接着说**——对 LLM 数字人来说，就是把用户已经听过的句子再放一遍。

卡顿间隙同理：客户端断粮了，但下一片已经在路上，此时同样给不出可信位置。

**所以：用位置之前先查 `HasPosition()`，不要只看 `IsPlaying`。**

## 度量生成器是否跟得上实时

时间轴找到的那些卡顿，正是你的生成器掉队的时刻，所以它们会作为数据返回：

```go
for _, gap := range tl.Gaps() {
    log.Printf("第 %d 个分片之后卡了 %v", gap.AfterIndex, gap.Duration)
}

stats := tl.Stats()
// Chunks, Audio, Gaps, GapTime, StartedAt, EndsAt, Elapsed()
```

`GapTime / Audio` 就是一个直接的卡顿率。这个比值上升意味着合成正在输给播放——用户听到的是断断续续的语音，值得配告警。

## API

| 方法 | 用途 |
| --- | --- |
| `New(opts...)` | 创建时间轴 |
| `Append(sentAt, duration)` | 按顺序记录一个分片 |
| `Insert(Chunk)` | 按显式下标记录，适用于乱序产出的场景 |
| `State()` / `StateAt(t)` | 客户端此刻 / 某一时刻在做什么 |
| `EndsAt()` | 还原出的播放终点 |
| `Gaps()` | 客户端断粮的那些卡顿 |
| `Stats()` | 汇总，含计算卡顿率所需的数据 |
| `Reset()` | 开始新的一段流 |
| `Len()` | 已记录的分片数 |

`State` 携带 `IsPlaying`、`Chunk`、`Offset`、`Remaining`，以及 `HasPosition()` 辅助方法。

选项：`WithTailBuffer(d)`、`WithNowFunc(f)`。

`Timeline` 并发安全——推流的 goroutine 可以一边记录分片，另一个 goroutine 一边查询客户端状态。

## 几个值得知道的约定

**区间是半开的。** 正好落在边界上的时刻归属于它之后的那一段，所以 `EndsAt()` 是「第一个不再播放的时刻」。分片边界同理。

**时长非正数的分片会被忽略。** 控制帧和空负载不占可闻时间。

**`StateAt` 把时刻作为参数传入**，这样对同一时刻连问几个问题（还在播吗、停在哪、还剩多少）时，拿到的答案来自同一个时间点，而不是几个略有差异的时间点。

## 基准测试

Apple M4 Pro，Go 1.25：

```
BenchmarkTimeline_Append-14                 83.81 ns/op    0 allocs/op
BenchmarkTimeline_StateAt/chunks-10-14      138.3 ns/op    0 allocs/op
BenchmarkTimeline_StateAt/chunks-100-14      1180 ns/op    0 allocs/op
BenchmarkTimeline_EndsAt-14                 618.5 ns/op    0 allocs/op
```

还原过程是一次线性遍历，零分配。一句话通常也就几十个分片。

## 测试

```bash
make test       # 带 race 检测、随机顺序
make lint
make benchmark
```

## 常见问题

**为什么不直接在客户端记录播放进度？** 能做就做。这个库针对的是客户端是浏览器、游戏引擎、或者你控制不了音频栈的设备——服务端手上只有下发时刻和时长。

**需要音频数据本身吗？** 不需要。每个分片只要 `SentAt` 和 `Duration`。

**分片乱序到达怎么办？** 用 `Insert` 并传入显式 `Index`。顺序是重要的：时间轴逐片推进，放错位置会让「哪次卡顿在哪段音频之前」全部错乱。

**只能用于语音吗？** 不限于，但语音是它最能发挥价值的场景。任何边生成边播放的音频流都有同样的问题。

## 参与贡献

请参阅 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[Apache License 2.0](LICENSE)
