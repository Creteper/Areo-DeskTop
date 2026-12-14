import React from 'react';
import logoMark from '../assets/images/logo-mark.png';

interface BrandLogoProps {
  size?: 'sm' | 'md' | 'lg';
  className?: string;
}

/**
 * Balanced minimalist brand lockup: transparent cutout 'A' ribbon mark + crisp proportional
 * "Areo DeskTop" typography (no oversized icon or tiny illegible text).
 */
export const BrandLogo: React.FC<BrandLogoProps> = ({ size = 'md', className = '' }) => {
  const cfg = {
    sm: { icon: 'h-5 w-5', gap: 'gap-2', text: 'text-[14px]' },
    md: { icon: 'h-6 w-6', gap: 'gap-2.5', text: 'text-[17px]' },
    lg: { icon: 'h-7 w-7', gap: 'gap-2.5', text: 'text-[20px]' },
  }[size];

  return (
    <div className={`inline-flex items-center ${cfg.gap} ${className}`}>
      <img
        src={logoMark}
        alt="Areo DeskTop"
        className={`${cfg.icon} shrink-0 object-contain drop-shadow-[0_1px_6px_rgba(255,255,255,0.18)]`}
      />
      <span
        className={`${cfg.text} inline-flex items-baseline gap-1 tracking-[-0.025em] leading-none`}
      >
        <span className="font-bold text-white">Areo</span>
        <span className="bg-gradient-to-r from-zinc-100 via-sky-200 to-zinc-300 bg-clip-text font-medium text-transparent">
          DeskTop
        </span>
      </span>
    </div>
  );
};
