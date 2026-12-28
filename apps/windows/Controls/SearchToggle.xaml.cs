using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media.Animation;
using System;
using Windows.System;

namespace Dit.Controls;

public sealed partial class SearchToggle : UserControl
{
    public event Action<string>? TextChanged;

    private double expandedWidth = 220;
    private bool expanded;

    public string Text
    {
        get => InputBox.Text ?? "";
        set => InputBox.Text = value ?? "";
    }

    public string PlaceholderText
    {
        get => InputBox.PlaceholderText;
        set
        {
            InputBox.PlaceholderText = value;
            ToolTipService.SetToolTip(OpenButton, string.IsNullOrEmpty(value) ? "搜索" : value);
        }
    }

    public double ExpandedWidth
    {
        get => expandedWidth;
        set => expandedWidth = value;
    }

    public SearchToggle()
    {
        InitializeComponent();
        OpenButton.Click += (_, _) => Expand();
        InputBox.TextChanged += (_, _) => TextChanged?.Invoke(Text);
        InputBox.LostFocus += (_, _) =>
        {
            if (string.IsNullOrWhiteSpace(Text)) Collapse();
        };
        InputBox.KeyDown += (_, e) =>
        {
            if (e.Key == VirtualKey.Escape)
            {
                InputBox.Text = "";
                Collapse();
                e.Handled = true;
            }
        };
    }

    private void Expand()
    {
        if (expanded) return;
        expanded = true;
        OpenButton.Visibility = Visibility.Collapsed;
        InputBox.Visibility = Visibility.Visible;
        InputBox.Opacity = 1;
        AnimateWidth(32, expandedWidth, null);
        InputBox.Focus(FocusState.Programmatic);
    }

    private void Collapse()
    {
        if (!expanded) return;
        expanded = false;
        InputBox.Opacity = 0;
        AnimateWidth(InputBox.ActualWidth > 0 ? InputBox.ActualWidth : expandedWidth, 32, () =>
        {
            if (!expanded)
            {
                InputBox.Visibility = Visibility.Collapsed;
                OpenButton.Visibility = Visibility.Visible;
            }
        });
    }

    private void AnimateWidth(double from, double to, Action? onCompleted)
    {
        var anim = new DoubleAnimation
        {
            From = from,
            To = to,
            Duration = new Duration(TimeSpan.FromMilliseconds(180)),
            EnableDependentAnimation = true,
            EasingFunction = new CubicEase { EasingMode = EasingMode.EaseOut }
        };
        var sb = new Storyboard();
        Storyboard.SetTarget(anim, InputBox);
        Storyboard.SetTargetProperty(anim, "Width");
        sb.Children.Add(anim);
        if (onCompleted != null)
        {
            sb.Completed += (_, _) => onCompleted();
        }
        sb.Begin();
    }
}
