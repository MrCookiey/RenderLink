using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace RenderLink;

internal sealed class Workspace : Form
{
    const string Home = "http://127.0.0.1:18444/";
    readonly WebView2 dashboard = new() { Dock = DockStyle.Fill };
    readonly bool smoke;
    Process engine;
    bool ready, ending;
    CoreWebView2Environment environment;

    [STAThread]
    static int Main(string[] args)
    {
        ApplicationConfiguration.Initialize();
        using var window = new Workspace(args.Contains("--smoke"));
        Application.Run(window);
        return Environment.ExitCode;
    }

    Workspace(bool test)
    {
        smoke = test;
        Text = "RenderLink • GPU server";
        StartPosition = FormStartPosition.CenterScreen;
        Size = new Size(1280, 820);
        MinimumSize = new Size(680, 480);
        BackColor = Color.FromArgb(38,28,25);
        Controls.Add(dashboard);
        Shown += async (_, _) => await StartEngine();
        FormClosing += (_, e) => {
            if (ending || !ready || e.CloseReason != CloseReason.UserClosing) return;
            e.Cancel = true;
            _ = dashboard.ExecuteScriptAsync("window.requestDesktopQuit()");
        };
        FormClosed += (_, _) => {
            ending = true;
            engine?.StandardInput.Close();
            engine?.Dispose();
        };
    }

    void Stop(string error = null)
    {
        if (ending) return;
        ending = true;
        if (error != null) {
            Environment.ExitCode = 1;
            if (!smoke) MessageBox.Show(this, error, "RenderLink", MessageBoxButtons.OK, MessageBoxIcon.Error);
        }
        Close();
    }

    static bool IsMedia(string value) =>
        Uri.TryCreate(value, UriKind.Absolute, out var u) && u.Scheme == "http" &&
        u.Host == "127.0.0.1" && u.Port == 8188 && u.UserInfo == "";

    async Task ShowMedia(string uri)
    {
        try {
            var popup = new Form { Text = uri.Contains("/view?") ? "RenderLink • Preview" : "ComfyUI",
                Size = new Size(1180, 780), StartPosition = FormStartPosition.CenterParent };
            var web = new WebView2 { Dock = DockStyle.Fill };
            popup.Controls.Add(web);
            popup.Show(this);
            await web.EnsureCoreWebView2Async(environment);
            web.CoreWebView2.Settings.IsWebMessageEnabled = false;
            web.CoreWebView2.NavigationStarting += (_, e) => e.Cancel = !IsMedia(e.Uri);
            web.CoreWebView2.NewWindowRequested += (_, e) => e.Handled = true;
            web.CoreWebView2.Navigate(uri);
        } catch (Exception ex) { if (!ending) MessageBox.Show(this, ex.Message, "Preview"); }
    }

    void HandleWindow(object sender, CoreWebView2NewWindowRequestedEventArgs e)
    {
        e.Handled = true;
        if (!e.IsUserInitiated) return;
        if (IsMedia(e.Uri)) { _ = ShowMedia(e.Uri); return; }
        if (e.Uri == "https://docs.comfy.org/installation/comfyui_portable_windows" ||
            e.Uri == "https://www.nvidia.com/en-us/drivers/")
            Process.Start(new ProcessStartInfo(e.Uri) { UseShellExecute = true });
    }

    async Task StartEngine()
    {
        try {
            var profile = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "RenderLink", "DesktopProfile");
            environment = await CoreWebView2Environment.CreateAsync(null, profile);
            await dashboard.EnsureCoreWebView2Async(environment);
            if (ending) return;
            var web = dashboard.CoreWebView2;
            web.Settings.AreDevToolsEnabled = false;
            web.Settings.AreBrowserAcceleratorKeysEnabled = false;
            web.Settings.AreDefaultContextMenusEnabled = false;
            web.Settings.IsWebMessageEnabled = false;
            web.NewWindowRequested += HandleWindow;
            web.NavigationStarting += (_, e) => {
                if (e.Uri != Home && !e.Uri.StartsWith("blob:" + Home, StringComparison.Ordinal)) e.Cancel = true;
            };
            web.DownloadStarting += (_, e) => {
                var hold = e.GetDeferral();
                BeginInvoke(new Action(() => {
                    try {
                        using var dialog = new SaveFileDialog { FileName = "RenderLink-pair.json",
                            Filter = "RenderLink pairing file (*.json)|*.json", OverwritePrompt = true };
                        e.Handled = true;
                        if (dialog.ShowDialog(this) == DialogResult.OK) e.ResultFilePath = dialog.FileName;
                        else e.Cancel = true;
                    } finally { hold.Complete(); }
                }));
            };
            var file = Path.Combine(AppContext.BaseDirectory, "RenderLinkCore.exe");
            engine = Process.Start(new ProcessStartInfo(file, "--desktop") {
                UseShellExecute = false, CreateNoWindow = true, RedirectStandardInput = true,
                RedirectStandardOutput = true, WorkingDirectory = AppContext.BaseDirectory
            });
            var key = await engine.StandardOutput.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(25));
            if (ending) return;
            if (key == null || key.Length != 64 || !key.All(Uri.IsHexDigit)) {
                Stop("Quit the previous RenderLink app before starting this one. Check that port 18444 is free.");
                return;
            }
            engine.Exited += (_, _) => {
                if (!ending && IsHandleCreated) BeginInvoke(new Action(() =>
                    Stop(ready && engine.ExitCode == 0 ? null : "RenderLink engine stopped unexpectedly.")));
            };
            engine.EnableRaisingEvents = true;
            var request = environment.CreateWebResourceRequest(Home, "GET", null, "X-Control: " + key);
            web.NavigateWithWebResourceRequest(request);
            for (int i = 0; i < 150 && !ending; i++) {
                await Task.Delay(250);
                if (ending) return;
                if (await web.ExecuteScriptAsync("document.documentElement.dataset.ready === 'yes' && !!document.getElementById('win')") == "true") {
                    ready = true;
                    if (smoke) Stop();
                    return;
                }
            }
            Stop("The desktop window could not connect to the local engine.");
        } catch (WebView2RuntimeNotFoundException) {
            Stop("Install Microsoft Edge WebView2 Evergreen Runtime and reopen RenderLink.");
        } catch (Exception ex) { Stop(ex.Message); }
    }
}
