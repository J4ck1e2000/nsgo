package android.widget;

import android.content.Context;
import android.view.View;

public class TextView extends View {
    public CharSequence text;

    public TextView(Context context) {
        super(context);
    }

    public void setText(CharSequence text) {
        this.text = text;
    }

    public void setTextColor(int color) {}

    public void setGravity(int gravity) {}

    public void setPadding(int left, int top, int right, int bottom) {}
}
