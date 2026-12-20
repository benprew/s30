package com.throwingbones.s30;

import androidx.appcompat.app.AppCompatActivity;
import android.os.Bundle;
import android.content.Intent;
import android.util.Log;

import go.Seq;
import com.throwingbones.s30.mobile.EbitenView;
import com.throwingbones.s30.mobile.Mobile;

public class MainActivity extends AppCompatActivity {

    private static final String TAG = "S30";
    private AndroidUpdateInstaller updateInstaller;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        Log.i(TAG, "onCreate: setting Seq context");
        Seq.setContext(getApplicationContext());
        Mobile.setSaveDir(getFilesDir().getAbsolutePath());
        Mobile.setCardCacheDir(getCacheDir().getAbsolutePath());
        updateInstaller = new AndroidUpdateInstaller(this);
        Mobile.setUpdateInstaller(getCacheDir().getAbsolutePath(), BuildConfig.VERSION_CODE, updateInstaller);
        Log.i(TAG, "onCreate: setting content view");
        setContentView(R.layout.activity_main);
        Log.i(TAG, "onCreate: done");
    }

    private EbitenView getEbitenView() {
        return (EbitenView) this.findViewById(R.id.ebitenview);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == AndroidUpdateInstaller.INSTALL_PERMISSION_REQUEST) {
            updateInstaller.onPermissionResult();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        this.getEbitenView().suspendGame();
        Mobile.saveGame();
    }

    @Override
    protected void onResume() {
        super.onResume();
        this.getEbitenView().resumeGame();
    }
}
