package com.rbeditor.sdl;

import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.view.WindowInsets;
import android.view.WindowInsetsController;

import java.io.File;

import org.libsdl.app.SDLActivity;

public class MainActivity extends SDLActivity {
    private boolean mStoragePromptChecked = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        // 先准备应用外部回退曲库目录（无需存储权限，路径为 Android/data/com.rbeditor.sdl/files/rb）。
        try {
            File ext = getExternalFilesDir(null);
            if (ext != null) {
                new File(ext, "rb").mkdirs();
            }
        } catch (Throwable ignored) {
        }

        super.onCreate(savedInstanceState);
        hideSystemBars();
    }

    @Override
    protected void onResume() {
        super.onResume();
        hideSystemBars();
        if (mStoragePromptChecked) {
            return;
        }
        // 等 SDL 线程和第一帧就绪后再打开系统权限页，避免从设置页返回时表面尚未创建导致黑屏。
        new Handler(Looper.getMainLooper()).postDelayed(new Runnable() {
            @Override
            public void run() {
                maybeRequestStoragePermission();
            }
        }, 1200);
    }

    private void maybeRequestStoragePermission() {
        if (mStoragePromptChecked) {
            return;
        }
        mStoragePromptChecked = true;
        if (Build.VERSION.SDK_INT < 30) {
            return;
        }
        try {
            if (Environment.isExternalStorageManager()) {
                return;
            }
            SharedPreferences sp = getSharedPreferences("rbeditor", MODE_PRIVATE);
            if (sp.getBoolean("asked_storage", false)) {
                return;
            }
            sp.edit().putBoolean("asked_storage", true).apply();
            Intent i = new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION);
            i.setData(Uri.parse("package:" + getPackageName()));
            startActivity(i);
        } catch (Throwable ignored) {
        }
    }

    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) {
            hideSystemBars();
        }
    }

    private void hideSystemBars() {
        if (Build.VERSION.SDK_INT >= 30) {
            try {
                WindowInsetsController c = getWindow().getInsetsController();
                if (c != null) {
                    c.hide(WindowInsets.Type.statusBars() | WindowInsets.Type.navigationBars());
                    c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                }
            } catch (Throwable ignored) {
            }
        }
    }
}