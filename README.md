# IconForge

Turn PNG and JPG images into Windows `.ico` files with several sizes in each file.

إنشاء أحمد سيد

![Image previews and size choices](iconforge-queue.jpg)
![A finished conversion](iconforge-result.jpg)

## Use it

1. Download `IconForge.exe` from [Releases](../../releases). This build is for 64-bit Windows and is unsigned.
2. Open it. The interface opens in your default browser and runs on your computer. Close the console window when you finish.
3. Drop one or more PNG or JPG files. Preview them at 16, 32 and 64 pixels, choose the sizes to include, then convert one image or the whole queue. Your browser may ask before saving multiple files.

Non-square images are centered with transparent padding. The browser presets go up to 256 px. Images are processed locally without an account or an internet connection. The browser upload limit is 20 MiB per request, and input images are limited to 24 megapixels.

For a one-off conversion from PowerShell:

```powershell
.\IconForge.exe -in logo.png -out logo.ico -sizes 16,32,48,256
```

## What was tested

- Go tests cover the icon directory, image sizes, transparent padding, the local API, and invalid input. `go vet` also passed.
- The Linux build served the interface in Chrome. I checked PNG and JPG previews and converted a PNG through the interface. ImageMagick read all seven sizes from a separate sample conversion.
- The Windows x64 executable was cross-compiled and checked as a Windows binary. It was **not run on a Windows device**. The screenshots are from Chrome on Linux.

## بالعربي

IconForge برنامج للويندوز بيحوّل صور PNG وJPG لأيقونات ICO فيها أكتر من مقاس. اسحب الصور، عاينها، واختار المقاسات، وحوّل صورة واحدة أو المجموعة كلها. التحويل على جهازك من غير إنترنت. اتجرّب التحويل والواجهة على لينكس، لكن ملف الويندوز ما اتجرّبش على جهاز ويندوز حقيقي.

إنشاء أحمد سيد

[MIT License](LICENSE)
