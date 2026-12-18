"""分析 RBHOT “=RBHOT=” 容器的编码方式（一次性调查脚本）。"""
import base64
import collections
import math
import os
import sys
import zipfile


def load_entry(path, name):
    with zipfile.ZipFile(path) as z:
        return z.read(name)


def split_container(blob):
    assert blob.startswith(b"=RBHOT="), blob[:8]
    head = blob[:12]
    payload = blob[12:]
    return head, payload


def entropy(b):
    if not b:
        return 0.0
    c = collections.Counter(b)
    n = len(b)
    return -sum((v / n) * math.log2(v / n) for v in c.values())


def main():
    path = sys.argv[1]
    name = sys.argv[2] if len(sys.argv) > 2 else "info"
    blob = load_entry(path, name)
    head, payload = split_container(blob)
    print("head:", head.hex(), "payload len:", len(payload))
    data = base64.b64decode(payload)
    print("decoded len:", len(data), "entropy: %.3f" % entropy(data))
    print("first 32:", data[:32].hex())
    print("last 16:", data[-16:].hex())

    # 已知明文前缀（官方 info 固定以 BOM + <?xml 开头）
    prefixes = [
        b"\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n",
        b"<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n",
    ]
    for pt in prefixes:
        ks = bytes(a ^ b for a, b in zip(data, pt))
        print("keystream(head %d):" % len(pt), ks.hex())
        # 找最小周期
        for period in range(1, 65):
            ok = all(ks[i] == ks[i % period] for i in range(len(ks)))
            if ok:
                print("   repeating XOR key period =", period, "key =", ks[:period].hex())
                break
        else:
            print("   无 <=64 的重复周期（不是重复密钥 XOR）")

    # 单字节 XOR 可打印率扫描
    best = []
    for k in range(256):
        d = bytes(x ^ k for x in data[:512])
        printable = sum(1 for x in d if 32 <= x < 127 or x in (9, 10, 13))
        best.append((printable / len(d), k))
    best.sort(reverse=True)
    print("single-byte XOR 最佳可打印率:", ["%.2f/0x%02x" % (r, k) for r, k in best[:4]])

    # 是否每个条目的前 12 字节一样（除 id）
    print("head per entry:")
    with zipfile.ZipFile(path) as z:
        for n in sorted(z.namelist())[:4]:
            b = z.read(n)
            print("  ", n, b[:12].hex())


if __name__ == "__main__":
    main()