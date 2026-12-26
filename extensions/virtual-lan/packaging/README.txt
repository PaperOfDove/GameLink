Game Link 虚拟局域网扩展（virtual-lan 1.0.0）
================================================

本目录是 Game Link 官方扩展包的安装内容：

  extension.json           扩展元数据（由已签名官方清单的 SHA-256 覆盖）
  gamelink-vlan-helper.exe 独立 Windows helper/服务（GameLinkVlanHelper）
  wintun.dll               WireGuard LLC 官方签名的 Wintun 0.14.1（amd64，未修改）
  LICENSE                  Game Link 扩展许可证（MIT）
  THIRD_PARTY_NOTICES.txt  第三方声明（含 Wintun 预编译二进制许可证全文）

安装/更新/卸载建议通过 Game Link 桌面“扩展”页由你手动点击完成：桌面会校验
Ed25519 清单签名、包 SHA-256/字节数、zip 结构与 extension.json，然后才解压并
经 UAC 调用本包的 gamelink-vlan-helper.exe install --user-sid <SID> 注册服务。
请勿手动从未知来源复制本目录文件，也不要单独运行 service 子命令。

功能边界：
  * 仅承载 IPv4 私网覆盖（RFC1918、/16../29）；无 IPv6、无 DHCP、无 ARP/L2、
    无默认网关/DNS/NAT/公网出口。访问互联网请使用你正常的网卡。
  * 虚拟适配器显示名固定为 “GameLink VLAN”；只把该适配器网络位置设为专用，
    并添加仅作用于 “GameLink VLAN” 适配器与本房间虚拟子网的入站防火墙规则
    （TCP/UDP 与 mDNS UDP 5353、SSDP UDP 1900 发现端口）。停用、桌面断开、
    卸载或服务启动清理时删除本扩展添加的规则。
  * 命名管道 \\.\pipe\GameLinkVlanHelper 仅允许 SYSTEM、Administrators 与安装时
    登记的交互用户 SID；每个连接须先 HELLO 握手，版本不符/超时/畸形帧即断开。
  * 防火墙/网络位置/适配器配置失败会回滚为未转发状态并通过 IPC 返回明确错误码；
    日志与错误不包含 IPv4 负载或凭据。
  * 仅官方扩展包可从 Game Link 的 GitHub Releases 获取；本包不包含签名文件，
    签名来自官方清单。

诊断命令（只读）：gamelink-vlan-helper.exe status / version / help
提权命令（由桌面 UAC 发起）：install --user-sid <SID>、uninstall、cleanup
