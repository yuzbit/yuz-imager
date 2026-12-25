"""All words on the site, English and Chinese. {n} = number of systems, {v} = app version."""

UI = {
    'en': dict(download='Download', other='中文', skip='Skip to content', also='Also useful', faq='Questions',
               free='Download free', formac='Download free for Mac', forwin='Download free for Windows',
               files={'macos': 'Mac', 'windows-amd64': 'Windows', 'windows-arm64': 'Windows on Arm'}),
    'zh': dict(download='下载', other='English', skip='跳到正文', also='相关页面', faq='常见问题',
               free='免费下载', formac='免费下载 Mac 版', forwin='免费下载 Windows 版',
               files={'macos': 'Mac', 'windows-amd64': 'Windows', 'windows-arm64': 'Windows Arm'}),
}

HOME = {
    'en': dict(
        title='Free USB Image Writer for Mac and Windows | Yuz Imager',
        desc='Yuz Imager is a free, open source USB image writer for Mac and Windows. Pick from {n} systems or open an ISO or IMG, write it to a USB drive and have it verified.',
        h1='The free USB image writer',
        lead='Make a bootable USB drive on Mac or Windows.',
        alt='Yuz Imager main window with Ubuntu Desktop and a 63 GB USB drive selected',
        points=[('{n} systems built in', 'Ubuntu, Debian, Fedora, Proxmox, TrueNAS and more. Or open your own ISO.'),
                ('Windows installers too', '<a href="/windows-usb/">Turn Microsoft’s ISO into an installer drive</a>, even on a Mac.'),
                ('Checked after writing', 'The drive is compared with the image, so you know it’s right.')],
        open_h='Free and open source',
        open_p='All the code is on GitHub under the MIT license. Read how your drive is written, build the app yourself, or help improve it.',
        source='View on GitHub', issue='Report a problem',
        faq=[('Is Yuz Imager really free?', 'Yes. There is no paid version, no trial period, no account and no advertising. The source code is <a href="https://github.com/yuzbit/yuz-imager">on GitHub</a>.'),
             ('Can I make a Windows 11 USB installer on a Mac?', 'Yes. Download the ISO from Microsoft, open it in Yuz Imager and write it. The finished drive starts PCs that use UEFI, which includes every PC that supports Windows 11.'),
             ('Why does Windows show a warning when I open it?', 'The Windows version isn’t code-signed yet, so SmartScreen doesn’t recognise it. Choose “More info”, then “Run anyway”. The Mac version is signed and notarized by Apple.'),
             ('What does the app send over the internet?', 'When it starts, it fetches the system list and reports its version, your system version, language and time zone with a random ID, so we know which versions are in use. If a write fails, it also sends the error, the sizes of the image and drive, and which system from the list it was; an image of your own is reported only as “local file”. Your files are never uploaded.')]),
    'zh': dict(
        title='免费写盘工具：Mac 和 Windows U 盘启动盘制作 | Yuz Imager',
        desc='Yuz Imager 是免费开源的 U 盘写盘工具，支持 Mac 和 Windows。内置 {n} 个系统，也能打开自己的 ISO、IMG 镜像，写入 U 盘或 SD 卡后自动校验，轻松制作启动盘。',
        h1='免费的 U 盘写盘工具',
        lead='在 Mac 和 Windows 上轻松制作 U 盘启动盘。',
        alt='Yuz Imager 主界面，已选择 Ubuntu Desktop 和一个 63 GB 的 U 盘',
        points=[('内置 {n} 个系统', 'Ubuntu、Debian、Fedora、Proxmox、TrueNAS 等，也能打开自己的 ISO。'),
                ('能做 Windows 安装盘', '<a href="/zh/windows-usb/">用微软官网的 ISO 制作</a>，Mac 上也能做。'),
                ('写完自动校验', '把 U 盘和镜像比对一遍，确认没有写错。')],
        open_h='免费，而且开源',
        open_p='全部代码都在 GitHub 上，采用 MIT 许可证。你可以查看它怎么写盘，自己编译，也可以一起改进。',
        source='在 GitHub 上查看', issue='反馈问题',
        faq=[('Yuz Imager 真的免费吗？', '是的。没有付费版，没有试用期，不用注册，也没有广告。源代码在 <a href="https://github.com/yuzbit/yuz-imager">GitHub</a> 上公开。'),
             ('Mac 上能制作 Windows 11 安装 U 盘吗？', '可以。从微软官网下载 ISO，用 Yuz Imager 打开并写入。做好的 U 盘可以启动 UEFI 电脑，支持 Windows 11 的电脑都是 UEFI。'),
             ('在 Windows 上打开时为什么有警告？', 'Windows 版还没有代码签名，所以 SmartScreen 不认识它。点“更多信息”，再点“仍要运行”。Mac 版已签名并通过苹果公证。'),
             ('软件会上传什么信息？', '启动时会获取系统列表，并用一个随机编号上报软件版本、系统版本、语言和时区，让我们了解哪些版本还有人在用。如果写入失败，还会上报错误信息、镜像和 U 盘的大小，以及写的是列表里的哪个系统；自己打开的镜像只会记为“本地文件”。你的文件不会被上传。')]),
}

GUIDES = {
    'windows-usb': {
        'en': dict(
            short='Windows USB guide', title='How to Make a Windows 11 USB Installer on Mac or PC, Free',
            desc='Make a bootable Windows 11 or 10 USB installer on a Mac or PC with the free Yuz Imager. What you need, each step, and how to start your PC from the drive.',
            h1='Make a Windows 11 USB installer on Mac or PC',
            lead='You need Microsoft’s ISO, a USB drive and Yuz Imager, which is free. The same steps work for Windows 10.',
            img='home', alt='Yuz Imager main window, where Open image is at the lower right', supply='USB drive, 8 GB or larger',
            need_h='What you need',
            need=['A USB drive of 8 GB or more. Everything on it will be erased.',
                  'A Mac with macOS 12 or later, or a PC with Windows 10 or 11.',
                  'A PC to install on that starts with UEFI. Every PC that supports Windows 11 does.'],
            steps_h='Steps',
            steps=[('Download the Windows ISO', 'Get it from Microsoft: <a href="https://www.microsoft.com/software-download/windows11">Windows 11</a> or <a href="https://www.microsoft.com/software-download/windows10">Windows 10</a>. For most PCs, choose the x64 version.'),
                   ('Open the ISO in Yuz Imager', 'Click Open image and choose the file, or drag it onto the window. A “Windows installer” label appears next to its name.'),
                   ('Select your USB drive', 'Plug it in and choose it at the bottom of the window. Check the name and size.'),
                   ('Click Write and confirm', 'Your Mac asks for your password; Windows asks for permission.'),
                   ('Wait until it says the drive is ready', 'Files are copied, then read back and checked.')],
            rest='<h2>Start the PC from the USB drive</h2><p>Plug the drive into the PC, turn it on and press the boot menu key straight away. It’s often F12, F11, F9 or Esc, depending on the maker. Choose the USB drive, and Windows Setup starts.</p>'
                 '<h2>If the drive doesn’t show up</h2><ul><li>Look for an entry that starts with “UEFI”. The drive doesn’t start in legacy BIOS or CSM mode.</li><li>Try another USB port, directly on the PC rather than through a hub.</li><li>Write the drive again, or use another one if checking fails.</li></ul>'
                 '<h2>Why not just copy the ISO?</h2><p>UEFI PCs start from FAT32 drives, but FAT32 can’t hold a file over 4 GB, and the main file in a Windows ISO is often larger than that. Yuz Imager splits it into parts that Windows Setup reads as one.</p>'),
        'zh': dict(
            short='Windows 安装盘教程', title='Win11 安装 U 盘制作教程：Mac 和 Windows 都能做 | Yuz Imager',
            desc='用免费的 Yuz Imager 在 Mac 或 Windows 上制作 Win11、Win10 安装 U 盘：需要准备什么、每一步怎么做，以及怎么从 U 盘启动电脑安装系统。',
            h1='制作 Windows 11 安装 U 盘',
            lead='准备好微软官网的 ISO、一个 U 盘和免费的 Yuz Imager，在 Mac 和 Windows 上都能做。Windows 10 的步骤也一样。',
            img='home', alt='Yuz Imager 主界面，右下方是“打开镜像”', supply='8 GB 或更大的 U 盘',
            need_h='需要准备',
            need=['一个 8 GB 或更大的 U 盘，上面的所有文件都会被抹掉。',
                  '一台 macOS 12 或更高版本的 Mac，或者 Windows 10、11 电脑。',
                  '要装系统的电脑需要支持 UEFI 启动。能装 Windows 11 的电脑都支持。'],
            steps_h='制作步骤',
            steps=[('下载 Windows ISO', '从微软官网下载：<a href="https://www.microsoft.com/zh-cn/software-download/windows11">Windows 11</a> 或 <a href="https://www.microsoft.com/zh-cn/software-download/windows10">Windows 10</a>。大多数电脑选 x64 版本。'),
                   ('用 Yuz Imager 打开 ISO', '点“打开镜像”选择文件，或者直接拖进窗口。文件名旁边会显示“Windows 安装盘”。'),
                   ('选择 U 盘', '插入 U 盘，在窗口下方选中它，核对一下名称和容量。'),
                   ('点“写入”并确认', 'Mac 会要求输入密码，Windows 会请求权限。'),
                   ('等到显示“U 盘已就绪”', '文件复制完以后，还会读回来检查一遍。')],
            rest='<h2>从 U 盘启动电脑</h2><p>把 U 盘插到要装系统的电脑上，开机后马上按启动菜单键。不同品牌的按键不一样，常见的有 F12、F11、F9 和 Esc。选择 U 盘，就会进入 Windows 安装程序。</p>'
                 '<h2>启动菜单里找不到 U 盘</h2><ul><li>选择以“UEFI”开头的那一项。传统 BIOS 或 CSM 模式不能从这个 U 盘启动。</li><li>换一个 USB 接口，直接插在电脑上，不要用扩展坞。</li><li>重新写一次。如果校验失败，换一个 U 盘。</li></ul>'
                 '<h2>为什么不能直接复制 ISO</h2><p>UEFI 电脑从 FAT32 格式的 U 盘启动，但 FAT32 放不下超过 4 GB 的文件，而 Windows ISO 里最大的文件往往超过 4 GB。Yuz Imager 会把它拆成几份，安装程序会当成一个文件读取。</p>'),
    },
    'linux-usb': {
        'en': dict(
            short='Linux USB guide', title='How to Make a Bootable Linux USB Drive, Free | Yuz Imager',
            desc='Make a bootable USB drive for Ubuntu, Debian, Fedora, Linux Mint and more on Mac or Windows with the free Yuz Imager. No need to find the ISO yourself.',
            h1='Make a bootable Linux USB drive',
            lead='Ubuntu, Debian, Fedora, Linux Mint, Arch Linux and many more are in the list, so you don’t need to look for the ISO. Yuz Imager is free.',
            img='systems', alt='The list of operating systems in Yuz Imager, sorted by category', supply='USB drive, 8 GB or larger',
            need_h='What you need',
            need=['A USB drive of 8 GB or more, which is enough for most systems. Everything on it will be erased.',
                  'A Mac with macOS 12 or later, or a PC with Windows 10 or 11.',
                  'An internet connection, unless you already have the image.'],
            steps_h='Steps',
            steps=[('Pick a system', 'Click one on the main window, or More to see all {n}. Then choose the version and edition below.'.replace('all {n}', 'the whole list')),
                   ('Select your USB drive', 'Plug it in and choose it at the bottom of the window. Check the name and size.'),
                   ('Click Write and confirm', 'Your Mac asks for your password; Windows asks for permission.'),
                   ('Wait until it says the drive is ready', 'The image is downloaded and checked against its official SHA-256, written, then compared with the drive.')],
            rest='<h2>Start from the USB drive</h2><p>Plug the drive in, turn the computer on and press the boot menu key straight away. It’s often F12, F11, F9 or Esc. On an Intel Mac, hold Option instead. Choose the USB drive to start.</p><p>Macs with Apple silicon can make these drives but can’t start from them.</p>'
                 '<h2>Your computer says the drive isn’t readable</h2><p>That’s normal after writing Linux. Your Mac or PC can’t read the Linux file system, but the drive works. Don’t format it; just eject it.</p>'
                 '<h2>Use the drive for files again</h2><p>Erase it in Disk Utility on a Mac, or in Disk Management on Windows. Choose exFAT to use it on both.</p>'),
        'zh': dict(
            short='Linux 启动盘教程', title='Linux U 盘启动盘制作教程：Ubuntu、Debian 等 | Yuz Imager',
            desc='用免费的 Yuz Imager 在 Mac 或 Windows 上制作 Ubuntu、Debian、Fedora、Linux Mint 等系统的 U 盘启动盘，不用自己找 ISO，下载、写入、校验一次完成。',
            h1='制作 Linux U 盘启动盘',
            lead='Ubuntu、Debian、Fedora、Linux Mint、Arch Linux 等系统都在列表里，不用自己找 ISO。Yuz Imager 完全免费。',
            img='systems', alt='Yuz Imager 里按类别排列的操作系统列表', supply='8 GB 或更大的 U 盘',
            need_h='需要准备',
            need=['一个 8 GB 或更大的 U 盘，够大多数系统用。上面的所有文件都会被抹掉。',
                  '一台 macOS 12 或更高版本的 Mac，或者 Windows 10、11 电脑。',
                  '能上网。如果已经有镜像文件，不联网也可以。'],
            steps_h='制作步骤',
            steps=[('选择系统', '在主界面点一个系统，或者点“更多”查看完整列表，然后在下方选择版本。'),
                   ('选择 U 盘', '插入 U 盘，在窗口下方选中它，核对一下名称和容量。'),
                   ('点“写入”并确认', 'Mac 会要求输入密码，Windows 会请求权限。'),
                   ('等到显示“U 盘已就绪”', '软件会下载镜像，用官方 SHA-256 校验，写入 U 盘，再和镜像比对一遍。')],
            rest='<h2>从 U 盘启动</h2><p>插入 U 盘，开机后马上按启动菜单键，常见的有 F12、F11、F9 和 Esc。Intel 芯片的 Mac 开机时按住 Option 键。选择 U 盘就能启动。</p><p>Apple 芯片的 Mac 可以制作启动盘，但不能用它启动。</p>'
                 '<h2>电脑提示无法读取 U 盘</h2><p>写入 Linux 之后这是正常的。Mac 和 Windows 读不了 Linux 的文件系统，但 U 盘没有问题。不要格式化，直接推出就行。</p>'
                 '<h2>恢复成普通 U 盘</h2><p>Mac 用“磁盘工具”，Windows 用“磁盘管理”，抹掉后重新格式化。选 exFAT 格式，两种电脑都能用。</p>'),
    },
    'rufus-for-mac': {
        'en': dict(
            short='Rufus for Mac', title='Rufus for Mac? A Free Alternative That Runs on macOS',
            desc='Rufus only runs on Windows. Yuz Imager is a free, open source alternative for Mac that makes Windows 11 and Linux USB drives. See how, and what differs.',
            h1='Looking for Rufus on a Mac?',
            lead='Rufus only runs on Windows; there is no Mac version. Yuz Imager is a free, open source app that makes bootable USB drives on a Mac, including Windows installers.',
            img='home', alt='Yuz Imager main window on a Mac, ready to write Ubuntu to a USB drive', supply='USB drive, 8 GB or larger',
            need_h='What you need',
            need=['A Mac with Apple silicon or Intel, and macOS 12 or later.', 'A USB drive of 8 GB or more. Everything on it will be erased.'],
            steps_h='Make a bootable USB drive on your Mac',
            steps=[('Pick what to write', 'Choose a system from the list, or open an ISO, such as <a href="/windows-usb/">Windows 11 from Microsoft</a>.'),
                   ('Select your USB drive', 'Choose it at the bottom of the window. Check the name and size.'),
                   ('Click Write and confirm', 'Your Mac asks for your password. The drive is checked after writing.')],
            rest='<h2>What Yuz Imager does like Rufus</h2><ul><li>Writes ISO and IMG files to USB drives.</li><li>Makes Windows installer drives, including Windows files over 4 GB.</li><li>Costs nothing and is open source.</li></ul>'
                 '<h2>What only Rufus does</h2><ul><li>Makes drives for old PCs that start with legacy BIOS. Yuz Imager’s Windows drives need UEFI.</li><li>Offers to remove the Windows 11 hardware checks, such as TPM.</li><li>Lets you choose the partition scheme and file system yourself.</li></ul><p>If you need one of these, use Rufus on a Windows PC.</p>'
                 '<p>Yuz Imager isn’t connected to Rufus or its author.</p>'),
        'zh': dict(
            short='Mac 版 Rufus 替代', title='Rufus 有 Mac 版吗？Mac 上免费的替代工具 | Yuz Imager',
            desc='Rufus 只有 Windows 版。Yuz Imager 是免费开源的 Mac 替代工具，可以制作 Win11 安装 U 盘和 Linux 启动盘。这里介绍使用步骤，以及它和 Rufus 的区别。',
            h1='在 Mac 上找 Rufus？',
            lead='Rufus 只能在 Windows 上运行，没有 Mac 版。Yuz Imager 免费开源，可以在 Mac 上制作 U 盘启动盘，也能做 Windows 安装盘。',
            img='home', alt='Mac 上的 Yuz Imager 主界面，准备把 Ubuntu 写入 U 盘', supply='8 GB 或更大的 U 盘',
            need_h='需要准备',
            need=['一台 macOS 12 或更高版本的 Mac，Apple 芯片和 Intel 都可以。', '一个 8 GB 或更大的 U 盘，上面的所有文件都会被抹掉。'],
            steps_h='在 Mac 上制作启动盘',
            steps=[('选择要写入的系统', '从列表里选一个，或者打开 ISO，比如<a href="/zh/windows-usb/">微软官网的 Windows 11</a>。'),
                   ('选择 U 盘', '在窗口下方选中它，核对一下名称和容量。'),
                   ('点“写入”并确认', 'Mac 会要求输入密码，写完后会自动校验。')],
            rest='<h2>和 Rufus 一样能做的</h2><ul><li>把 ISO、IMG 镜像写入 U 盘。</li><li>制作 Windows 安装盘，也能处理超过 4 GB 的安装文件。</li><li>免费，而且开源。</li></ul>'
                 '<h2>只有 Rufus 能做的</h2><ul><li>制作传统 BIOS 老电脑用的启动盘。Yuz Imager 做的 Windows 安装盘只支持 UEFI。</li><li>去掉 Windows 11 的 TPM 等硬件检查。</li><li>自己选择分区方式和文件系统。</li></ul><p>如果需要这些功能，请在 Windows 电脑上使用 Rufus。</p>'
                 '<p>Yuz Imager 与 Rufus 及其作者没有关系。</p>'),
    },
}
