# Generate a YTGo icon: rounded red square with a white play triangle.
Add-Type -AssemblyName System.Drawing

$size = 512
$bmp = New-Object System.Drawing.Bitmap($size, $size)
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
$g.Clear([System.Drawing.Color]::Transparent)

# --- rounded-rectangle path (radius 110) ---
$r = [float]110
$sizeF = [float]$size
$path = New-Object System.Drawing.Drawing2D.GraphicsPath
$path.AddArc([float]0, [float]0, $r, $r, 180, 90)
$path.AddArc($sizeF - $r, [float]0, $r, $r, 270, 90)
$path.AddArc($sizeF - $r, $sizeF - $r, $r, $r, 0, 90)
$path.AddArc([float]0, $sizeF - $r, $r, $r, 90, 90)
$path.CloseFigure()

# --- background: YouTube-red diagonal gradient (PointF constructor) ---
$c1 = [System.Drawing.Color]::FromArgb(255, 255, 92, 92)   # #FF5C5C
$c2 = [System.Drawing.Color]::FromArgb(255, 225, 0, 0)     # #E10000
$topLeft = New-Object System.Drawing.PointF([float]0, [float]0)
$botRight = New-Object System.Drawing.PointF($sizeF, $sizeF)
$grad = New-Object System.Drawing.Drawing2D.LinearGradientBrush($topLeft, $botRight, $c1, $c2)
$g.FillPath($grad, $path)

# --- white play triangle, bounding-box centred on the 512 canvas (256,256) ---
# Width 170, height 180: left base x=171, right vertex x=341, top y=166, bottom y=346.
$tri = [System.Drawing.Point[]]@(
    (New-Object System.Drawing.Point(171, 166)),
    (New-Object System.Drawing.Point(171, 346)),
    (New-Object System.Drawing.Point(341, 256))
)
$g.FillPolygon([System.Drawing.Brushes]::White, $tri)

$bmp.Save("L:\Projects\YTGo\ui\icon.png", [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose()
$bmp.Dispose()
Write-Host "Icon written: 512x512"
